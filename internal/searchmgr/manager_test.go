// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package searchmgr

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"letgo/internal/api"
	"letgo/internal/engineinfo"
	"letgo/internal/rpc"
	addrpkg "letgo/internal/rpc/addr"
)

const helperEnv = "LETGO_TEST_SEARCH_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "1" {
		runHelperProcess()
		return
	}
	os.Exit(m.Run())
}

// runHelperProcess 是被测管理器拉起的最小搜索子进程替身：按下发环境变量
// 监听内部 HTTP 地址，校验 token 后响应 healthz/search/filter，并在 stdin
// EOF 时退出。/internal/filter 记录的开关可以通过 /internal/filterstate
// 读回，用于断言运行中的热更新路径。
func runHelperProcess() {
	listen := strings.TrimSpace(os.Getenv(rpc.EnvSearchListen))
	token := strings.TrimSpace(os.Getenv(rpc.EnvSearchToken))
	if listen == "" || token == "" {
		fmt.Fprintln(os.Stderr, "helper: missing listen/token")
		os.Exit(2)
	}
	startAdult := strings.TrimSpace(os.Getenv(rpc.EnvSearchFilterAdult)) == "1"
	startSpam := strings.TrimSpace(os.Getenv(rpc.EnvSearchFilterSpam)) == "1"
	var mu sync.Mutex
	adult, spam := startAdult, startSpam
	a, err := addrpkg.Parse(listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper: parse addr:", err)
		os.Exit(2)
	}
	ln, cleanup, err := addrpkg.Listen(a)
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper: listen:", err)
		os.Exit(2)
	}
	defer cleanup()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"unauthorized"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/healthz":
			_, _ = io.WriteString(w, `{"ok":true}`)
		case "/internal/search":
			_ = json.NewEncoder(w).Encode(api.SearchTorrentsResult{
				Results: []api.TorrentSearchItem{{InfoHash: strings.Repeat("A", 40), Name: "helper", Magnet: "magnet:?xt=urn:btih:" + strings.Repeat("A", 40)}},
			})
		case "/internal/filter":
			var req struct {
				Adult bool `json:"adult"`
				Spam  bool `json:"spam"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"bad body"}`)
				return
			}
			mu.Lock()
			adult, spam = req.Adult, req.Spam
			mu.Unlock()
			_, _ = io.WriteString(w, `{"ok":true}`)
		case "/internal/filterstate":
			mu.Lock()
			out := map[string]bool{"adult": adult, "spam": spam}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(out)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	srv := &http.Server{Handler: h}
	done := make(chan struct{})
	go func() {
		_ = srv.Serve(ln)
		close(done)
	}()
	// 托盘关闭 stdin 管道后优雅退出。
	_, _ = io.Copy(io.Discard, os.Stdin)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	<-done
}

func writeHelperWrapper(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell wrapper helper is unix-only")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "letgo-search")
	content := "#!/bin/sh\n" +
		"if [ \"$1\" = \"-config\" ]; then shift 2; fi\n" +
		"export " + helperEnv + "=1\n" +
		"exec \"" + exe + "\"\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	exe := writeHelperWrapper(t)
	m := New(Config{ConfigDir: dir, Executable: exe})
	m.restartDelays = []time.Duration{50 * time.Millisecond, 100 * time.Millisecond}
	m.stableDuration = time.Minute
	m.stopGrace = 2 * time.Second
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = m.Stop(ctx)
	})
	return m, dir
}

func sessionPid(m *Manager) int {
	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil {
		return 0
	}
	return processPid(s)
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestEnsureWritesDiscoveryAndServes(t *testing.T) {
	m, dir := newTestManager(t)
	if m.Running() {
		t.Fatal("should not be running before Ensure")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Ensure(ctx); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if !m.Running() {
		t.Fatal("should be running after Ensure")
	}
	info, err := engineinfo.ReadNamed(dir, engineinfo.SearchFileName)
	if err != nil {
		t.Fatalf("read discovery: %v", err)
	}
	if info.Addr == "" || info.Token == "" || info.Transport != "http" || info.PID <= 0 || info.ConfigDir != dir {
		t.Fatalf("discovery info mismatch: %+v", info)
	}
	path := engineinfo.PathNamed(dir, engineinfo.SearchFileName)
	if st, err := os.Stat(path); err != nil {
		t.Fatalf("stat discovery: %v", err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("discovery permission = %o, want 600", st.Mode().Perm())
	}

	// 通过发现文件访问 helper 的 healthz 与 search。
	a, err := addrpkg.Parse(info.Addr)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return addrpkg.DialContext(ctx, a) },
	}}
	req, _ := http.NewRequest(http.MethodGet, "http://letgo-search/internal/healthz", nil)
	req.Header.Set("Authorization", "Bearer "+info.Token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("healthz request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status=%d", resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodPost, "http://letgo-search/internal/search", strings.NewReader(`{"query":"x"}`))
	req.Header.Set("Authorization", "Bearer "+info.Token)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("search request: %v", err)
	}
	var sr api.SearchTorrentsResult
	_ = json.NewDecoder(resp.Body).Decode(&sr)
	resp.Body.Close()
	if len(sr.Results) != 1 || sr.Results[0].Name != "helper" {
		t.Fatalf("search response=%+v", sr)
	}

	if err := m.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if m.Running() {
		t.Fatal("should not be running after Stop")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("discovery file should be removed after Stop: %v", err)
	}
	if a.Network == "unix" {
		if _, err := os.Stat(a.Address); !os.IsNotExist(err) {
			t.Fatalf("socket should be removed after Stop: %v", err)
		}
	}
}

func TestApplyTogglesLifecycle(t *testing.T) {
	m, dir := newTestManager(t)
	if err := m.Apply(api.Settings{TorrentSearch: false}); err != nil {
		t.Fatalf("Apply false: %v", err)
	}
	if m.Running() {
		t.Fatal("disabled settings should not start process")
	}
	if err := m.Apply(api.Settings{TorrentSearch: true}); err != nil {
		t.Fatalf("Apply true: %v", err)
	}
	if !m.Running() {
		t.Fatal("enabled settings should start process")
	}
	if _, err := engineinfo.ReadNamed(dir, engineinfo.SearchFileName); err != nil {
		t.Fatalf("discovery missing after enable: %v", err)
	}
	if err := m.Apply(api.Settings{TorrentSearch: false}); err != nil {
		t.Fatalf("Apply false again: %v", err)
	}
	if m.Running() {
		t.Fatal("disabled settings should stop process")
	}
	if _, err := os.Stat(engineinfo.PathNamed(dir, engineinfo.SearchFileName)); !os.IsNotExist(err) {
		t.Fatalf("discovery should be removed after disable: %v", err)
	}
}

// helperFilterState 从 helper 子进程读回当前生效的成人/垃圾过滤开关。
func helperFilterState(t *testing.T, dir string) (adult, spam bool) {
	t.Helper()
	info, err := engineinfo.ReadNamed(dir, engineinfo.SearchFileName)
	if err != nil {
		t.Fatalf("read discovery: %v", err)
	}
	a, err := addrpkg.Parse(info.Addr)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return addrpkg.DialContext(ctx, a) },
	}}
	defer client.CloseIdleConnections()
	req, _ := http.NewRequest(http.MethodGet, "http://letgo-search/internal/filterstate", nil)
	req.Header.Set("Authorization", "Bearer "+info.Token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("filterstate request: %v", err)
	}
	defer resp.Body.Close()
	var got struct {
		Adult bool `json:"adult"`
		Spam  bool `json:"spam"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode filterstate: %v", err)
	}
	return got.Adult, got.Spam
}

func TestApplySyncsFilterFlags(t *testing.T) {
	m, dir := newTestManager(t)
	// 启动即带上过滤开关（环境变量路径）。
	if err := m.Apply(api.Settings{TorrentSearch: true, TorrentSearchAdultFilter: true}); err != nil {
		t.Fatalf("Apply enable: %v", err)
	}
	if adult, spam := helperFilterState(t, dir); !adult || spam {
		t.Fatalf("startup env flags not applied: adult=%v spam=%v", adult, spam)
	}

	// 运行中改开关：必须热更新，不重启子进程。
	pidBefore := sessionPid(m)
	if err := m.Apply(api.Settings{TorrentSearch: true, TorrentSearchSpamFilter: true}); err != nil {
		t.Fatalf("Apply toggle filters: %v", err)
	}
	if adult, spam := helperFilterState(t, dir); adult || !spam {
		t.Fatalf("hot update not applied: adult=%v spam=%v", adult, spam)
	}
	if pidAfter := sessionPid(m); pidAfter != pidBefore {
		t.Fatalf("filter hot update should not restart process: %d -> %d", pidBefore, pidAfter)
	}
}

func TestRestartAfterCrashAndStopCancelsRestart(t *testing.T) {
	m, dir := newTestManager(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Ensure(ctx); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	pid1 := sessionPid(m)
	if pid1 == 0 {
		t.Fatal("missing pid after Ensure")
	}
	// 杀掉子进程模拟异常崩溃。
	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		t.Fatal("missing session")
	}
	_ = s.cmd.Process.Kill()

	waitFor(t, 3*time.Second, func() bool {
		p := sessionPid(m)
		return m.Running() && p != 0 && p != pid1
	}, "restarted process with new pid")
	info, err := engineinfo.ReadNamed(dir, engineinfo.SearchFileName)
	if err != nil || info.PID != sessionPid(m) {
		t.Fatalf("discovery should point to restarted pid: info=%+v err=%v pid=%d", info, err, sessionPid(m))
	}

	// 再次杀掉后立刻 Stop：待重启定时器必须被取消，不会重新拉起。
	m.mu.Lock()
	s = m.session
	m.mu.Unlock()
	_ = s.cmd.Process.Kill()
	if err := m.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if m.Running() {
		t.Fatal("process should stay stopped after Stop")
	}
	if _, err := os.Stat(engineinfo.PathNamed(dir, engineinfo.SearchFileName)); !os.IsNotExist(err) {
		t.Fatalf("discovery should not exist after Stop: %v", err)
	}
}

func TestEnsureFailsWithMissingExecutable(t *testing.T) {
	m := New(Config{ConfigDir: t.TempDir(), Executable: filepath.Join(t.TempDir(), "missing-letgo-search")})
	if err := m.Ensure(context.Background()); err == nil {
		t.Fatal("Ensure should fail for missing executable")
	}
	if m.Running() {
		t.Fatal("should not report running")
	}
	if err := m.Apply(api.Settings{TorrentSearch: false}); err != nil {
		t.Fatalf("Apply false should be no-op: %v", err)
	}
}

func TestResolveSearchExecutableIn(t *testing.T) {
	dir := t.TempDir()
	if _, err := resolveSearchExecutableIn(dir); err == nil {
		t.Fatal("missing executable should error")
	}
	name := "letgo-search"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := resolveSearchExecutableIn(dir)
	if err != nil || got != path {
		t.Fatalf("got=%q err=%v", got, err)
	}
}
