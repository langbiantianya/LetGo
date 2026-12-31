// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package enginesync 从运行中的下载引擎拉取 BT 任务的已缓存种子元数据，
// 供搜索子进程补全本地索引。它只读取 <config>/engine.json 发现文件并经
// 本机 HTTP JSON RPC 调用 list / export_torrent，不依赖搜索业务的其他包。
package enginesync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"letgo/internal/engineinfo"
	addrpkg "letgo/internal/rpc/addr"
	"letgo/internal/search/metadata"
	"letgo/internal/urlkind"
)

const (
	defaultClientTimeout = 10 * time.Second
	maxResponseBytes     = 32 << 20
	engineRPCPrefix      = "/letgo.v1.DownloadService/"
	methodList           = "list"
	methodExportTorrent  = "export_torrent"
)

// ErrEngineNotRunning 表示当前没有可发现的下载引擎会话。
var ErrEngineNotRunning = errors.New("下载引擎未运行")

// Config 控制元数据同步客户端。
type Config struct {
	// ConfigDir 是托盘、下载引擎与搜索子进程共用的运行目录，engine.json 位于其中。
	ConfigDir string
	// MaxFiles 限制每条索引记录保留的文件条目数；<=0 不截断。
	MaxFiles int
	// ClientTimeout 是单次引擎 RPC 请求超时；<=0 使用 10 秒。
	ClientTimeout time.Duration
	// Logger 保留给调用方扩展日志；当前同步只返回错误由调用方决定是否记录。
	Logger *log.Logger
}

// Item 是一条从下载引擎导出的索引记录。
type Item struct {
	Record    metadata.Record
	CreatedAt time.Time
}

// Result 是一次同步的结果。
type Result struct {
	// Tasks 是引擎列表里的 BT 任务数。
	Tasks int
	// Exported 是本次成功导出并解析的元数据条数。
	Exported int
	// Skipped 是导出或解析失败的 BT 任务数（例如磁力链接尚未拿到元数据）。
	Skipped int
	// Items 是本次新导出成功、需要写入索引的记录。
	Items []Item
}

// Stats 是同步运行统计。
type Stats struct {
	Enabled     bool   `json:"enabled"`
	Tasks       int    `json:"tasks"`
	Runs        int64  `json:"runs"`
	Errors      int64  `json:"errors"`
	Exported    int64  `json:"exported"`
	Skipped     int64  `json:"skipped"`
	LastSuccess int64  `json:"last_success,omitempty"`
	LastError   string `json:"last_error,omitempty"`
}

// Syncer 拉取并缓存已导出元数据的 BT 任务 ID，避免每次轮询重复导出。
type Syncer struct {
	cfg Config

	syncMu  sync.Mutex
	seen    map[string]struct{}
	statsMu sync.Mutex
	stats   Stats
}

// New 构造同步客户端。
func New(cfg Config) *Syncer {
	if cfg.ClientTimeout <= 0 {
		cfg.ClientTimeout = defaultClientTimeout
	}
	if cfg.Logger == nil {
		cfg.Logger = log.Default()
	}
	return &Syncer{cfg: cfg, seen: map[string]struct{}{}}
}

// Stats 返回当前统计快照。
func (s *Syncer) Stats() Stats {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	return s.stats
}

type engineTask struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Protocol  string    `json:"protocol"`
	CreatedAt time.Time `json:"created_at"`
}

type listRequest struct {
	Filter string `json:"filter"`
	Sort   string `json:"sort"`
}

type listResponse struct {
	Tasks []engineTask `json:"tasks"`
}

type exportTorrentRequest struct {
	ID string `json:"id"`
}

type exportTorrentResponse struct {
	Data []byte `json:"data"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// Sync 执行一次列表与元数据拉取。下载引擎未运行时返回 ErrEngineNotRunning。
func (s *Syncer) Sync(ctx context.Context) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	info, err := s.readEngine()
	if err != nil {
		if !errors.Is(err, ErrEngineNotRunning) {
			s.recordError(err)
		}
		return Result{}, err
	}
	client, tr, err := s.newHTTPClient(info)
	if err != nil {
		s.recordError(err)
		return Result{}, err
	}
	defer tr.CloseIdleConnections()

	var listed listResponse
	if err := s.do(ctx, client, info, methodList, listRequest{Filter: "all", Sort: "created_desc"}, &listed); err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		s.recordError(err)
		return Result{}, err
	}

	btTasks := make([]engineTask, 0, len(listed.Tasks))
	current := make(map[string]struct{}, len(listed.Tasks))
	for _, task := range listed.Tasks {
		if !isBTTask(task) || strings.TrimSpace(task.ID) == "" {
			continue
		}
		btTasks = append(btTasks, task)
		current[task.ID] = struct{}{}
	}
	for id := range s.seen {
		if _, ok := current[id]; !ok {
			delete(s.seen, id)
		}
	}

	res := Result{Tasks: len(btTasks), Items: []Item{}}
	for _, task := range btTasks {
		if _, ok := s.seen[task.ID]; ok {
			continue
		}
		var exported exportTorrentResponse
		if err := s.do(ctx, client, info, methodExportTorrent, exportTorrentRequest{ID: task.ID}, &exported); err != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			res.Skipped++
			continue
		}
		if len(exported.Data) == 0 {
			res.Skipped++
			continue
		}
		rec, err := metadata.ParseTorrent(exported.Data, s.cfg.MaxFiles)
		if err != nil {
			res.Skipped++
			continue
		}
		s.seen[task.ID] = struct{}{}
		res.Exported++
		res.Items = append(res.Items, Item{Record: rec, CreatedAt: task.CreatedAt})
	}
	s.recordSuccess(res)
	return res, nil
}

func (s *Syncer) readEngine() (engineinfo.Info, error) {
	if strings.TrimSpace(s.cfg.ConfigDir) == "" {
		return engineinfo.Info{}, ErrEngineNotRunning
	}
	info, err := engineinfo.Read(s.cfg.ConfigDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return engineinfo.Info{}, ErrEngineNotRunning
		}
		return engineinfo.Info{}, fmt.Errorf("读取下载引擎发现文件: %w", err)
	}
	if strings.TrimSpace(info.Addr) == "" || strings.TrimSpace(info.Token) == "" {
		return engineinfo.Info{}, errors.New("下载引擎发现文件缺少地址或 token")
	}
	return info, nil
}

func (s *Syncer) newHTTPClient(info engineinfo.Info) (*http.Client, *http.Transport, error) {
	if t := strings.ToLower(strings.TrimSpace(info.Transport)); t != "" && t != "http" {
		return nil, nil, fmt.Errorf("不支持的下载引擎传输协议 %q", info.Transport)
	}
	a, err := addrpkg.Parse(info.Addr)
	if err != nil {
		return nil, nil, fmt.Errorf("解析下载引擎地址 %q: %w", info.Addr, err)
	}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return addrpkg.DialContext(ctx, a)
		},
		MaxIdleConns:    4,
		IdleConnTimeout: 30 * time.Second,
	}
	return &http.Client{Transport: tr}, tr, nil
}

func (s *Syncer) do(ctx context.Context, client *http.Client, info engineinfo.Info, method string, in, out any) error {
	payload, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("构造下载引擎请求失败: %w", err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, s.cfg.ClientTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost,
		"http://letgo-engine"+engineRPCPrefix+method, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("构造下载引擎请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+info.Token)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("调用下载引擎 %s 失败: %w", method, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("读取下载引擎响应失败: %w", err)
	}
	if len(raw) > maxResponseBytes {
		return errors.New("下载引擎响应过大")
	}
	if resp.StatusCode != http.StatusOK {
		var er errorResponse
		if json.Unmarshal(raw, &er) == nil && strings.TrimSpace(er.Error) != "" {
			return fmt.Errorf("下载引擎返回错误: %s", er.Error)
		}
		return fmt.Errorf("下载引擎返回 HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析下载引擎响应失败: %w", err)
	}
	return nil
}

func (s *Syncer) recordSuccess(res Result) {
	s.statsMu.Lock()
	s.stats.Tasks = res.Tasks
	s.stats.Runs++
	s.stats.Exported += int64(res.Exported)
	s.stats.Skipped += int64(res.Skipped)
	s.stats.LastSuccess = time.Now().Unix()
	s.stats.LastError = ""
	s.statsMu.Unlock()
}

func (s *Syncer) recordError(err error) {
	s.statsMu.Lock()
	s.stats.Errors++
	s.stats.LastError = err.Error()
	s.statsMu.Unlock()
}

func isBTTask(task engineTask) bool {
	protocol := strings.TrimSpace(task.Protocol)
	if strings.EqualFold(protocol, string(urlkind.ProtoBT)) {
		return true
	}
	if protocol == "" {
		return urlkind.IsBitTorrent(task.URL)
	}
	return false
}
