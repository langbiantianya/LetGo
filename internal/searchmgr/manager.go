// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package searchmgr 管理独立种子搜索子进程（letgo-search）的生命周期与连接。
//
// 托盘主进程持有本管理器：它按 TorrentSearch 设置拉起同目录的
// letgo-search，写入 <config>/search.json 发现文件；子进程异常退出且
// 仍处于启用状态时按退避自动重启；托盘退出或关闭开关时通过关闭 stdin
// 管道触发优雅退出，超时强杀兜底。
//
// 托盘侧只链接本包，不链接 internal/search/... 搜索业务实现。
package searchmgr

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"letgo/internal/api"
	"letgo/internal/engineinfo"
	"letgo/internal/logging"
	"letgo/internal/rpc"
	addrpkg "letgo/internal/rpc/addr"
)

const (
	listenTimeout   = 5 * time.Second
	stopGrace       = 8 * time.Second
	killWait        = 2 * time.Second
	socketSuffixLen = 16
)

// Config 是创建管理器所需的参数。
type Config struct {
	// ConfigDir 是 --config 指定的运行目录（search.sqlite 与 search.json 所在）。
	ConfigDir string
	// Executable 可覆盖同目录 letgo-search 的默认查找；主要供测试使用。
	Executable string
	// Transport 覆盖托盘与搜索子进程之间的传输协议；缺省 http。
	Transport string
}

// Manager 管理至多一个搜索子进程会话。
type Manager struct {
	configDir string
	exe       string
	transport string

	// 测试可调参数。
	stopGrace      time.Duration
	restartDelays  []time.Duration
	stableDuration time.Duration

	startMu sync.Mutex

	mu           sync.Mutex
	session      *session
	wantRunning  bool
	restartTimer *time.Timer
	restartGen   uint64
	restartStep  int

	// 内置索引成人/垃圾过滤开关，随设置热更新到运行中的搜索子进程。
	filterAdult bool
	filterSpam  bool
}

type session struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	addr       string
	startedAt  time.Time
	exited     chan struct{}
	done       chan struct{}
	finishOnce sync.Once
	exitErr    error

	discoveryDir   string
	discoveryToken string
}

// New 创建搜索子进程管理器；子进程此时尚未拉起。
func New(cfg Config) *Manager {
	transport := strings.TrimSpace(cfg.Transport)
	if transport == "" {
		transport = "http"
	}
	return &Manager{
		configDir:      cfg.ConfigDir,
		exe:            cfg.Executable,
		transport:      transport,
		stopGrace:      stopGrace,
		restartDelays:  []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second},
		stableDuration: 30 * time.Second,
	}
}

// Running 报告搜索子进程会话是否存活。
func (m *Manager) Running() bool {
	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return false
	}
	select {
	case <-s.exited:
		return false
	default:
		return true
	}
}

// Apply 按设置中的 TorrentSearch 开关启停搜索子进程，并把成人/垃圾过滤
// 开关同步给运行中的子进程（热更新，不重启爬虫）。
func (m *Manager) Apply(settings api.Settings) error {
	if !settings.TorrentSearch {
		return m.Stop(context.Background())
	}
	m.mu.Lock()
	m.filterAdult = settings.TorrentSearchAdultFilter
	m.filterSpam = settings.TorrentSearchSpamFilter
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), listenTimeout+2*time.Second)
	defer cancel()
	if err := m.Ensure(ctx); err != nil {
		return err
	}
	return m.pushFilter(ctx)
}

// pushFilter 把当前过滤开关 POST 给运行中的搜索子进程 /internal/filter。
// 会话已退出时静默返回：重启路径会从环境变量带上新值。
func (m *Manager) pushFilter(ctx context.Context) error {
	m.mu.Lock()
	s := m.session
	adult, spam := m.filterAdult, m.filterSpam
	m.mu.Unlock()
	if s == nil {
		return nil
	}
	a, err := addrpkg.Parse(s.addr)
	if err != nil {
		return fmt.Errorf("searchmgr: 解析搜索进程地址: %w", err)
	}
	body, err := json.Marshal(map[string]bool{"adult": adult, "spam": spam})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://letgo-search/internal/filter", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.discoveryToken)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return addrpkg.DialContext(ctx, a)
			},
		},
	}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		select {
		case <-s.exited:
			return nil
		default:
		}
		return fmt.Errorf("searchmgr: 下发种子搜索过滤设置: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	select {
	case <-s.exited:
		return nil
	default:
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("searchmgr: 下发种子搜索过滤设置失败: HTTP %d", resp.StatusCode)
	}
	return nil
}

// Ensure 确保搜索子进程已启动并监听就绪。并发调用串行化，重复调用在会话
// 存活时不产生副作用。
func (m *Manager) Ensure(ctx context.Context) error {
	m.mu.Lock()
	m.wantRunning = true
	m.cancelRestartLocked()
	m.mu.Unlock()

	m.startMu.Lock()
	defer m.startMu.Unlock()
	if m.Running() {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return m.startLocked(ctx)
}

// Stop 优雅关闭搜索子进程：关闭 stdin 管道触发 EOF，超时再强杀兜底。
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	m.wantRunning = false
	m.cancelRestartLocked()
	m.mu.Unlock()

	m.startMu.Lock()
	defer m.startMu.Unlock()
	return m.stopLocked(ctx)
}

func (m *Manager) cancelRestartLocked() {
	m.restartGen++
	m.restartStep = 0
	if m.restartTimer != nil {
		m.restartTimer.Stop()
		m.restartTimer = nil
	}
}

func (m *Manager) stopLocked(ctx context.Context) error {
	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return nil
	}
	logging.Println("searchmgr: stopping torrent search process")
	s.closeStdin()

	grace := m.stopGrace
	waitCtx := ctx
	var cancel context.CancelFunc
	if waitCtx == nil {
		waitCtx = context.Background()
	}
	waitCtx, cancel = context.WithTimeout(waitCtx, grace)
	defer cancel()

	select {
	case <-s.done:
		return nil
	case <-waitCtx.Done():
	}

	logging.Printf("searchmgr: torrent search process did not exit in time, killing it")
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	select {
	case <-s.done:
	case <-time.After(killWait):
		logging.Printf("searchmgr: torrent search process still not reaped after kill")
	}
	if errors.Is(waitCtx.Err(), context.Canceled) {
		return waitCtx.Err()
	}
	return nil
}

func (m *Manager) startLocked(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	exe := m.exe
	if exe == "" {
		var err error
		exe, err = resolveSearchExecutable()
		if err != nil {
			return err
		}
	}
	addr, err := resolveSearchAddr()
	if err != nil {
		return err
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	a, err := addrpkg.Parse(addr)
	if err != nil {
		return fmt.Errorf("searchmgr: 解析监听地址 %q: %w", addr, err)
	}

	args := make([]string, 0, 2)
	if m.configDir != "" {
		args = append(args, "-config", m.configDir)
	}
	m.mu.Lock()
	filterAdult, filterSpam := m.filterAdult, m.filterSpam
	m.mu.Unlock()
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(),
		rpc.EnvSearchChild+"=1",
		rpc.EnvSearchListen+"="+addr,
		rpc.EnvSearchToken+"="+token,
		rpc.EnvSearchTransport+"="+m.transport,
		rpc.EnvSearchFilterAdult+"="+envFlagValue(filterAdult),
		rpc.EnvSearchFilterSpam+"="+envFlagValue(filterSpam),
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("searchmgr: 创建搜索进程 stdin 管道: %w", err)
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return fmt.Errorf("searchmgr: spawn 搜索子进程: %w", err)
	}
	logging.Printf("searchmgr: started torrent search pid=%d addr=%s transport=%s",
		cmd.Process.Pid, addr, m.transport)

	s := &session{
		cmd:            cmd,
		stdin:          stdin,
		addr:           addr,
		startedAt:      time.Now(),
		exited:         make(chan struct{}),
		done:           make(chan struct{}),
		discoveryDir:   m.configDir,
		discoveryToken: token,
	}
	go func() {
		s.exitErr = cmd.Wait()
		close(s.exited)
	}()

	listenCtx, cancelListen := context.WithTimeout(ctx, listenTimeout)
	err = waitListening(listenCtx, a)
	cancelListen()
	if err != nil {
		m.abortStart(s)
		return fmt.Errorf("searchmgr: 搜索进程监听 %s 未就绪: %w", addr, err)
	}
	select {
	case <-s.exited:
		m.abortStart(s)
		return fmt.Errorf("searchmgr: 搜索进程在启动期间退出: %v", s.exitErr)
	default:
	}

	m.mu.Lock()
	m.session = s
	m.mu.Unlock()

	if m.configDir != "" {
		info := engineinfo.Info{
			Version:   engineinfo.Version,
			Addr:      addr,
			Token:     token,
			Transport: m.transport,
			PID:       cmd.Process.Pid,
			ConfigDir: m.configDir,
		}
		if err := engineinfo.WriteNamed(m.configDir, engineinfo.SearchFileName, info); err != nil {
			logging.Printf("searchmgr: write search discovery file: %v", err)
		}
	}

	go func() {
		<-s.exited
		m.handleExit(s)
	}()
	return nil
}

func (m *Manager) abortStart(s *session) {
	s.closeStdin()
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	select {
	case <-s.exited:
	case <-time.After(killWait):
	}
	s.finish(m)
}

func (m *Manager) handleExit(s *session) {
	ran := time.Since(s.startedAt)
	logging.Printf("searchmgr: torrent search pid=%d exited after %s: %v", processPid(s), ran.Round(time.Second), s.exitErr)
	m.mu.Lock()
	if m.session == s {
		m.session = nil
	}
	s.finish(m)
	var gen uint64
	if m.wantRunning {
		delay := m.nextRestartDelayLocked(ran >= m.stableDuration)
		gen = m.restartGen
		if m.restartTimer == nil {
			m.restartTimer = time.AfterFunc(delay, func() { m.restartTick(gen) })
			logging.Printf("searchmgr: scheduling torrent search restart in %s", delay)
		}
	}
	m.mu.Unlock()
}

func (m *Manager) nextRestartDelayLocked(stable bool) time.Duration {
	if stable || len(m.restartDelays) == 0 {
		m.restartStep = 0
	}
	if len(m.restartDelays) == 0 {
		return 2 * time.Second
	}
	idx := m.restartStep
	if idx >= len(m.restartDelays) {
		idx = len(m.restartDelays) - 1
	}
	if m.restartStep < len(m.restartDelays) {
		m.restartStep++
	}
	return m.restartDelays[idx]
}

func (m *Manager) restartTick(gen uint64) {
	m.mu.Lock()
	if gen != m.restartGen || !m.wantRunning {
		m.mu.Unlock()
		return
	}
	m.restartTimer = nil
	m.mu.Unlock()

	m.startMu.Lock()
	m.mu.Lock()
	want := m.wantRunning && gen == m.restartGen
	m.mu.Unlock()
	if !want {
		m.startMu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), listenTimeout+2*time.Second)
	err := m.startLocked(ctx)
	cancel()
	m.startMu.Unlock()
	if err == nil {
		return
	}
	logging.Printf("searchmgr: restart torrent search failed: %v", err)
	m.mu.Lock()
	if m.wantRunning && gen == m.restartGen && m.restartTimer == nil {
		delay := m.nextRestartDelayLocked(false)
		m.restartTimer = time.AfterFunc(delay, func() { m.restartTick(gen) })
		logging.Printf("searchmgr: scheduling torrent search retry in %s", delay)
	}
	m.mu.Unlock()
}

func (s *session) finish(m *Manager) {
	s.finishOnce.Do(func() {
		s.closeStdin()
		if err := engineinfo.RemoveIfTokenNamed(s.discoveryDir, engineinfo.SearchFileName, s.discoveryToken); err != nil {
			logging.Printf("searchmgr: remove search discovery file: %v", err)
		}
		if a, err := addrpkg.Parse(s.addr); err == nil && a.Network == "unix" {
			_ = os.Remove(a.Address)
		}
		close(s.done)
	})
}

func (s *session) closeStdin() {
	if s.stdin == nil {
		return
	}
	_ = s.stdin.Close()
}

// ResolveExecutable 返回与托盘程序同目录的 letgo-search 路径。
func ResolveExecutable() (string, error) {
	return resolveSearchExecutable()
}

func resolveSearchExecutable() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("searchmgr: resolve self executable: %w", err)
	}
	return resolveSearchExecutableIn(filepath.Dir(self))
}

func resolveSearchExecutableIn(dir string) (string, error) {
	name := "letgo-search"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidate := filepath.Join(dir, name)
	info, err := os.Stat(candidate)
	if err != nil {
		return "", fmt.Errorf("searchmgr: 找不到种子搜索程序 %s: %w", candidate, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("searchmgr: %s 不是普通文件", candidate)
	}
	return candidate, nil
}

func resolveSearchAddr() (string, error) {
	if runtime.GOOS == "windows" {
		ln, err := netListenTCPLoopback()
		if err != nil {
			return "", fmt.Errorf("searchmgr: 选择回环端口: %w", err)
		}
		port := ln.Addr().String()
		// 取最后一段端口，构造 127.0.0.1:<port>。
		if i := strings.LastIndex(port, ":"); i >= 0 {
			port = port[i+1:]
		}
		_ = ln.Close()
		return "tcp:127.0.0.1:" + port, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	sub := filepath.Join(dir, "letgo")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		return "", fmt.Errorf("searchmgr: mkdir %s: %w", sub, err)
	}
	suffix, err := randomToken()
	if err != nil {
		return "", err
	}
	return "unix:" + filepath.Join(sub, "search-"+suffix[:socketSuffixLen]+".sock"), nil
}

func netListenTCPLoopback() (net.Listener, error) {
	return net.Listen("tcp", "127.0.0.1:0")
}

func waitListening(ctx context.Context, a addrpkg.Addr) error {
	var last error
	for {
		conn, err := addrpkg.DialContext(ctx, a)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		last = err
		select {
		case <-ctx.Done():
			if last != nil {
				return last
			}
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// envFlagValue 把布尔开关编码成子进程约定的 "1"/"0"。
func envFlagValue(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("searchmgr: random token: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func processPid(s *session) int {
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		return 0
	}
	return s.cmd.Process.Pid
}
