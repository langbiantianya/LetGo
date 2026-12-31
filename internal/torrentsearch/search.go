// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package torrentsearch 是引擎侧的种子搜索客户端：读取 <config>/search.json
// 发现文件，经本机 unix socket（Windows 回环 TCP）上的内部 HTTP JSON 接口
// 调用 letgo-search 子进程，把结果归一成契约层 DTO。
package torrentsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"letgo/internal/api"
	"letgo/internal/engineinfo"
	addrpkg "letgo/internal/rpc/addr"
)

const (
	defaultWaitTimeout    = 2 * time.Second
	defaultClientTimeout  = 20 * time.Second
	maxResponseBytes      = 8 << 20
	searchPageSize        = 200
	discoveryPollInterval = 50 * time.Millisecond
)

// ErrSearchNotStarted 在搜索子进程尚未就绪时返回给调用方。
var ErrSearchNotStarted = errors.New("种子搜索引擎未启动，请在设置 → 实验室中开启种子搜索")

// allowedCategories 只开放非成人一级分类；500（成人）不提供入口。
var allowedCategories = map[int]bool{
	0: true, 100: true, 200: true, 300: true, 400: true, 600: true,
}

// DiscoveryConfig 配置发现客户端。
type DiscoveryConfig struct {
	// ConfigDir 是托盘与引擎共用的运行目录，search.json 位于其中。
	ConfigDir string
	// WaitTimeout 是找不到发现文件时等待其出现的最长时间；<=0 使用 2s。
	WaitTimeout time.Duration
	// ClientTimeout 是单次搜索 HTTP 请求超时；<=0 使用 20s。
	ClientTimeout time.Duration
}

// DiscoveryClient 通过发现文件连接 letgo-search 子进程。
type DiscoveryClient struct {
	configDir     string
	waitTimeout   time.Duration
	clientTimeout time.Duration

	mu     sync.Mutex
	cached *cachedConn
}

type cachedConn struct {
	key    string
	info   engineinfo.Info
	addr   addrpkg.Addr
	client *http.Client
	tr     *http.Transport
}

// NewDiscoveryClient 构造搜索客户端。
func NewDiscoveryClient(cfg DiscoveryConfig) *DiscoveryClient {
	wait := cfg.WaitTimeout
	if wait <= 0 {
		wait = defaultWaitTimeout
	}
	timeout := cfg.ClientTimeout
	if timeout <= 0 {
		timeout = defaultClientTimeout
	}
	return &DiscoveryClient{
		configDir:     cfg.ConfigDir,
		waitTimeout:   wait,
		clientTimeout: timeout,
	}
}

// Close 关闭缓存的空闲连接。
func (c *DiscoveryClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cached != nil {
		c.cached.tr.CloseIdleConnections()
		c.cached = nil
	}
}

type searchRequest struct {
	Query    string `json:"query"`
	Category int    `json:"category"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// Search 按关键词与分类调用搜索子进程。
func (c *DiscoveryClient) Search(ctx context.Context, query string, category int) ([]api.TorrentSearchItem, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("搜索关键词不能为空")
	}
	if !allowedCategories[category] {
		return nil, fmt.Errorf("不支持的种子分类: %d", category)
	}
	body, err := json.Marshal(searchRequest{
		Query:    q,
		Category: category,
		Page:     1,
		PageSize: searchPageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("构造搜索请求失败: %w", err)
	}
	var out api.SearchTorrentsResult
	if err := c.do(ctx, http.MethodPost, "/internal/search", body, &out); err != nil {
		return nil, err
	}
	if out.Results == nil {
		out.Results = []api.TorrentSearchItem{}
	}
	return out.Results, nil
}

// ListPlugins 读取搜索子进程的插件目录（含停用与错误条目）。
func (c *DiscoveryClient) ListPlugins(ctx context.Context) ([]api.SearchPlugin, error) {
	var out api.SearchPluginsResult
	if err := c.do(ctx, http.MethodGet, "/internal/plugins", nil, &out); err != nil {
		return nil, err
	}
	if out.Plugins == nil {
		out.Plugins = []api.SearchPlugin{}
	}
	return out.Plugins, nil
}

// ReloadPlugins 让搜索子进程重新扫描插件目录并返回最新清单。
func (c *DiscoveryClient) ReloadPlugins(ctx context.Context) ([]api.SearchPlugin, error) {
	var out struct {
		OK      bool               `json:"ok"`
		Plugins []api.SearchPlugin `json:"plugins"`
	}
	if err := c.do(ctx, http.MethodPost, "/internal/plugins/reload", []byte("{}"), &out); err != nil {
		return nil, err
	}
	if out.Plugins == nil {
		out.Plugins = []api.SearchPlugin{}
	}
	return out.Plugins, nil
}

// SetPluginEnabled 启用或停用指定插件并返回最新清单。
func (c *DiscoveryClient) SetPluginEnabled(ctx context.Context, file string, enabled bool) ([]api.SearchPlugin, error) {
	body, err := json.Marshal(api.SearchPluginSetEnabledParams{File: file, Enabled: enabled})
	if err != nil {
		return nil, fmt.Errorf("构造插件请求失败: %w", err)
	}
	var out api.SearchPluginsResult
	if err := c.do(ctx, http.MethodPost, "/internal/plugins/enable", body, &out); err != nil {
		return nil, err
	}
	if out.Plugins == nil {
		out.Plugins = []api.SearchPlugin{}
	}
	return out.Plugins, nil
}

// DeletePlugin 删除指定插件文件并返回最新清单。
func (c *DiscoveryClient) DeletePlugin(ctx context.Context, file string) ([]api.SearchPlugin, error) {
	body, err := json.Marshal(api.SearchPluginFileParams{File: file})
	if err != nil {
		return nil, fmt.Errorf("构造插件请求失败: %w", err)
	}
	var out api.SearchPluginsResult
	if err := c.do(ctx, http.MethodPost, "/internal/plugins/delete", body, &out); err != nil {
		return nil, err
	}
	if out.Plugins == nil {
		out.Plugins = []api.SearchPlugin{}
	}
	return out.Plugins, nil
}

// ImportPluginZip 将本地 zip 插件包交给搜索子进程校验安装，并返回导入文件名与最新清单。
func (c *DiscoveryClient) ImportPluginZip(ctx context.Context, data []byte) (api.SearchPluginImportZipResult, error) {
	body, err := json.Marshal(api.SearchPluginImportZipParams{Data: data})
	if err != nil {
		return api.SearchPluginImportZipResult{}, fmt.Errorf("构造插件导入请求失败: %w", err)
	}
	var out api.SearchPluginImportZipResult
	if err := c.do(ctx, http.MethodPost, "/internal/plugins/import", body, &out); err != nil {
		return api.SearchPluginImportZipResult{}, err
	}
	if out.Imported == nil {
		out.Imported = []string{}
	}
	if out.Plugins == nil {
		out.Plugins = []api.SearchPlugin{}
	}
	return out, nil
}

// do 向已发现的搜索子进程发送一次内部 HTTP JSON 请求并把响应解码到 out。
func (c *DiscoveryClient) do(ctx context.Context, method, path string, body []byte, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	info, conn, err := c.connect(ctx)
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.clientTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, "http://letgo-search"+path, reader)
	if err != nil {
		return fmt.Errorf("构造搜索请求失败: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+info.Token)

	resp, err := conn.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return fmt.Errorf("搜索请求超时: %w", err)
		}
		return fmt.Errorf("种子搜索引擎不可用: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("读取搜索结果失败: %w", err)
	}
	if len(raw) > maxResponseBytes {
		return errors.New("搜索结果响应过大")
	}
	if resp.StatusCode != http.StatusOK {
		var er errorResponse
		if json.Unmarshal(raw, &er) == nil && strings.TrimSpace(er.Error) != "" {
			if resp.StatusCode == http.StatusUnauthorized {
				return fmt.Errorf("种子搜索服务鉴权失败: %s", er.Error)
			}
			return fmt.Errorf("种子搜索引擎返回错误: %s", er.Error)
		}
		return fmt.Errorf("种子搜索源返回 HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("解析搜索结果失败: %w", err)
	}
	return nil
}

// connect 读取发现文件并返回（必要时创建的）HTTP 连接缓存。发现文件在
// waitTimeout 内尚未出现或不可用时返回 ErrSearchNotStarted。
func (c *DiscoveryClient) connect(ctx context.Context) (engineinfo.Info, *cachedConn, error) {
	deadline := time.Now().Add(c.waitTimeout)
	for {
		if c.configDir == "" {
			return engineinfo.Info{}, nil, ErrSearchNotStarted
		}
		info, err := engineinfo.ReadNamed(c.configDir, engineinfo.SearchFileName)
		if err == nil && strings.TrimSpace(info.Addr) != "" && strings.TrimSpace(info.Token) != "" {
			conn, cerr := c.connFor(info)
			if cerr == nil {
				return info, conn, nil
			}
		}
		if time.Now().After(deadline) {
			return engineinfo.Info{}, nil, ErrSearchNotStarted
		}
		select {
		case <-ctx.Done():
			return engineinfo.Info{}, nil, ctx.Err()
		case <-time.After(discoveryPollInterval):
		}
	}
}

func (c *DiscoveryClient) connFor(info engineinfo.Info) (*cachedConn, error) {
	if t := strings.ToLower(strings.TrimSpace(info.Transport)); t != "" && t != "http" {
		return nil, fmt.Errorf("不支持的搜索服务传输协议 %q", info.Transport)
	}
	key := info.Addr + "\x00" + info.Token
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cached != nil && c.cached.key == key {
		return c.cached, nil
	}
	a, err := addrpkg.Parse(info.Addr)
	if err != nil {
		return nil, fmt.Errorf("解析搜索服务地址 %q: %w", info.Addr, err)
	}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return addrpkg.DialContext(ctx, a)
		},
		MaxIdleConns:    2,
		IdleConnTimeout: 30 * time.Second,
	}
	conn := &cachedConn{
		key:    key,
		info:   info,
		addr:   a,
		client: &http.Client{Transport: tr},
		tr:     tr,
	}
	if c.cached != nil {
		c.cached.tr.CloseIdleConnections()
	}
	c.cached = conn
	return conn, nil
}
