// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package plugin 基于 gopher-lua 实现外部种子站 Lua 插件运行时。
//
// 每个插件文件在独立 LState 与 goroutine 中执行，带超时与 panic 隔离；
// 插件只能访问宿主注入的 http/json/url/log API，不暴露文件系统与命令执行。
package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"

	_ "embed"
)

//go:embed builtin/apibay.lua
var builtinApibay []byte

const (
	maxBodyBytes       = 8 << 20
	defaultHTTPTimeout = 10 * time.Second

	maxPluginZipBytes   = 4 << 20
	maxPluginLuaBytes   = 1 << 20
	maxPluginTotalBytes = 4 << 20
	maxPluginZipEntries = 64
)

// Meta 是插件声明的元信息。
type Meta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Categories  []int  `json:"categories"`
}

// Info 是插件管理界面展示的单条目录信息（含停用状态与加载错误）。
type Info struct {
	File        string `json:"file"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Categories  []int  `json:"categories"`
	Enabled     bool   `json:"enabled"`
	Error       string `json:"error,omitempty"`
}

// Result 是一条插件搜索结果。
type Result struct {
	InfoHash string
	Name     string
	Size     int64
	Seeders  int
	Leechers int
	Added    int64
	Category int
	NumFiles int
	Status   string
}

// Config 控制插件运行时。
type Config struct {
	Dir        string
	Timeout    time.Duration
	MaxResults int
	HTTPClient *http.Client
	Logger     *log.Logger
}

// Outcome 是单个插件的执行结果。
type Outcome struct {
	ID     string
	Source string
	Items  []Result
	Err    error
}

type cachedPlugin struct {
	path    string
	file    string // 规范文件名（始终以 .lua 结尾；停用态磁盘后缀为 .lua.disabled）
	enabled bool
	modTime time.Time
	size    int64
	meta    Meta
	proto   *lua.FunctionProto
	loadErr error
}

// Stats 统计插件调用情况。
type Stats struct {
	Searches int64 `json:"searches"`
	Errors   int64 `json:"errors"`
	Timeouts int64 `json:"timeouts"`
	Loaded   int   `json:"loaded"`
}

// Manager 管理插件目录加载与调用。
type Manager struct {
	cfg      Config
	logger   *log.Logger
	client   *http.Client
	mu       sync.Mutex
	cache    map[string]*cachedPlugin
	searches atomic.Int64
	errs     atomic.Int64
	timeouts atomic.Int64
}

// NewManager 构造插件运行时。
func NewManager(cfg Config) *Manager {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.MaxResults <= 0 {
		cfg.MaxResults = 200
	}
	if cfg.Logger == nil {
		cfg.Logger = log.Default()
	}
	client := cfg.HTTPClient
	if client == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = http.ProxyFromEnvironment
		client = &http.Client{Transport: tr}
	}
	return &Manager{
		cfg:    cfg,
		logger: cfg.Logger,
		client: client,
		cache:  make(map[string]*cachedPlugin),
	}
}

// Reload 清空编译缓存，下次搜索时重新扫描并编译插件目录。
func (m *Manager) Reload() {
	m.mu.Lock()
	m.cache = make(map[string]*cachedPlugin)
	m.mu.Unlock()
}

// Stats 返回运行时统计。
func (m *Manager) Stats() Stats {
	m.mu.Lock()
	loaded := 0
	for _, p := range m.cache {
		if p.enabled && p.loadErr == nil {
			loaded++
		}
	}
	m.mu.Unlock()
	return Stats{
		Searches: m.searches.Load(),
		Errors:   m.errs.Load(),
		Timeouts: m.timeouts.Load(),
		Loaded:   loaded,
	}
}

// List 返回当前目录内已启用且成功加载的插件元信息（按文件名排序）。
func (m *Manager) List() []Meta {
	plugins := m.scan()
	out := make([]Meta, 0, len(plugins))
	for _, p := range plugins {
		if p.enabled && p.loadErr == nil {
			out = append(out, p.meta)
		}
	}
	return out
}

// Catalog 返回目录内全部插件（含停用与编译失败者），供管理界面展示。
func (m *Manager) Catalog() []Info {
	plugins := m.scan()
	out := make([]Info, 0, len(plugins))
	for _, p := range plugins {
		meta := p.meta
		if meta.ID == "" {
			base := strings.TrimSuffix(p.file, filepath.Ext(p.file))
			meta.ID = base
			meta.Name = base
		}
		if meta.Name == "" {
			meta.Name = meta.ID
		}
		cats := append([]int(nil), meta.Categories...)
		if cats == nil {
			cats = []int{}
		}
		info := Info{
			File:        p.file,
			ID:          meta.ID,
			Name:        meta.Name,
			Version:     meta.Version,
			Description: meta.Description,
			Categories:  cats,
			Enabled:     p.enabled,
		}
		if p.loadErr != nil {
			info.Error = p.loadErr.Error()
		}
		out = append(out, info)
	}
	return out
}

func (m *Manager) scan() []*cachedPlugin {
	dir := m.cfg.Dir
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.logger.Printf("plugin: read dir %s: %v", dir, err)
		}
		return nil
	}
	type pluginFile struct {
		actual    string
		canonical string
		enabled   bool
	}
	var files []pluginFile
	seenCanonical := make(map[string]bool)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		lower := strings.ToLower(name)
		canonical := ""
		enabled := false
		switch {
		case strings.HasSuffix(lower, ".lua"):
			canonical, enabled = name, true
		case strings.HasSuffix(lower, ".lua.disabled"):
			canonical = name[:len(name)-len(".disabled")]
		default:
			continue
		}
		if canonical == "" || strings.HasPrefix(canonical, ".") || seenCanonical[canonical] {
			continue
		}
		seenCanonical[canonical] = true
		files = append(files, pluginFile{actual: name, canonical: canonical, enabled: enabled})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].canonical < files[j].canonical })

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cache == nil {
		m.cache = make(map[string]*cachedPlugin)
	}
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[filepath.Join(dir, f.actual)] = true
	}
	// 清理已被删除或改名的文件缓存。
	for path := range m.cache {
		if !seen[path] {
			delete(m.cache, path)
		}
	}

	out := make([]*cachedPlugin, 0, len(files))
	for _, f := range files {
		path := filepath.Join(dir, f.actual)
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if c, ok := m.cache[path]; ok && c.modTime.Equal(info.ModTime()) && c.size == info.Size() && c.enabled == f.enabled {
			out = append(out, c)
			continue
		}
		c := m.compileFile(path, f.canonical, info, f.enabled)
		m.cache[path] = c
		out = append(out, c)
	}
	return out
}

func (m *Manager) compileFile(path, name string, info os.FileInfo, enabled bool) *cachedPlugin {
	fallbackID := strings.TrimSuffix(name, filepath.Ext(name))
	if fallbackID == "" {
		fallbackID = name
	}
	c := &cachedPlugin{
		path:    path,
		file:    name,
		enabled: enabled,
		modTime: info.ModTime(),
		size:    info.Size(),
		meta:    Meta{ID: fallbackID, Name: fallbackID},
	}
	src, err := os.ReadFile(path)
	if err != nil {
		c.loadErr = err
		return c
	}
	proto, meta, err := m.compileSource(name, fallbackID, src)
	if err != nil {
		c.loadErr = err
		m.logger.Printf("plugin: %s: %v", name, c.loadErr)
		return c
	}
	c.proto = proto
	c.meta = meta
	return c
}

// compileSource 校验并编译插件源码，返回可执行原型与声明的元信息。
func (m *Manager) compileSource(filename, fallbackID string, src []byte) (*lua.FunctionProto, Meta, error) {
	chunk, err := parse.Parse(bytes.NewReader(src), filename)
	if err != nil {
		return nil, Meta{}, fmt.Errorf("parse: %w", err)
	}
	proto, err := lua.Compile(chunk, filename)
	if err != nil {
		return nil, Meta{}, fmt.Errorf("compile: %w", err)
	}
	meta, err := m.inspect(proto, filename, fallbackID)
	if err != nil {
		return nil, Meta{}, err
	}
	return proto, meta, nil
}

func (m *Manager) inspect(proto *lua.FunctionProto, filename, fallbackID string) (Meta, error) {
	L := newSandboxState()
	defer L.Close()
	m.installAPI(L, context.Background())
	fn := L.NewFunctionFromProto(proto)
	L.Push(fn)
	if err := L.PCall(0, 0, nil); err != nil {
		return Meta{}, fmt.Errorf("load: %w", err)
	}
	meta := Meta{ID: fallbackID, Name: fallbackID}
	pt := L.GetGlobal("plugin")
	if tbl, ok := pt.(*lua.LTable); ok {
		if v := L.GetField(tbl, "id"); v != lua.LNil {
			meta.ID = lua.LVAsString(v)
		}
		if v := L.GetField(tbl, "name"); v != lua.LNil {
			meta.Name = lua.LVAsString(v)
		}
		if v := L.GetField(tbl, "version"); v != lua.LNil {
			meta.Version = lua.LVAsString(v)
		}
		if v := L.GetField(tbl, "description"); v != lua.LNil {
			meta.Description = lua.LVAsString(v)
		}
		if v := L.GetField(tbl, "categories"); v != lua.LNil {
			if ct, ok := v.(*lua.LTable); ok {
				for i := 1; ; i++ {
					item := ct.RawGetInt(i)
					if item == lua.LNil {
						break
					}
					if n, ok := luaToInt(item); ok {
						meta.Categories = append(meta.Categories, n)
					}
				}
			}
		}
	}
	if meta.ID == "" {
		meta.ID = fallbackID
	}
	if meta.Name == "" {
		meta.Name = meta.ID
	}
	if fn, ok := L.GetGlobal("search").(*lua.LFunction); !ok || fn == nil {
		return Meta{}, errors.New("missing global function search(query, opts)")
	}
	return meta, nil
}

// SearchAll 并发调用所有插件并返回各自结果。
func (m *Manager) SearchAll(ctx context.Context, query string, category, page int) []Outcome {
	m.searches.Add(1)
	all := m.scan()
	plugins := make([]*cachedPlugin, 0, len(all))
	for _, p := range all {
		if p.enabled {
			plugins = append(plugins, p)
		}
	}
	if len(plugins) == 0 {
		return nil
	}
	outcomes := make([]Outcome, len(plugins))
	var wg sync.WaitGroup
	for i, p := range plugins {
		wg.Add(1)
		go func(i int, p *cachedPlugin) {
			defer wg.Done()
			id := p.meta.ID
			if id == "" {
				id = "unknown"
			}
			source := p.meta.Name
			if source == "" {
				source = id
			}
			if p.loadErr != nil {
				m.errs.Add(1)
				outcomes[i] = Outcome{ID: id, Source: source, Err: p.loadErr}
				return
			}
			items, err := m.execute(ctx, p, query, category, page)
			if err != nil {
				m.errs.Add(1)
				if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
					m.timeouts.Add(1)
				}
				m.logger.Printf("plugin: %s search: %v", id, err)
			}
			outcomes[i] = Outcome{ID: id, Source: source, Items: items, Err: err}
		}(i, p)
	}
	wg.Wait()
	return outcomes
}

func (m *Manager) execute(parent context.Context, p *cachedPlugin, query string, category, page int) (items []Result, err error) {
	ctx, cancel := context.WithTimeout(parent, m.cfg.Timeout)
	defer cancel()

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()

	L := newSandboxState()
	defer L.Close()
	L.SetContext(ctx)
	m.installAPI(L, ctx)
	fn := L.NewFunctionFromProto(p.proto)
	L.Push(fn)
	if err := L.PCall(0, 0, nil); err != nil {
		return nil, fmt.Errorf("load: %w", err)
	}
	searchFn, ok := L.GetGlobal("search").(*lua.LFunction)
	if !ok || searchFn == nil {
		return nil, errors.New("missing global function search(query, opts)")
	}
	opts := L.NewTable()
	L.SetField(opts, "category", lua.LNumber(category))
	L.SetField(opts, "page", lua.LNumber(page))
	L.Push(searchFn)
	L.Push(lua.LString(query))
	L.Push(opts)
	if err := L.PCall(2, 2, nil); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	errVal := L.Get(-1)
	retVal := L.Get(-2)
	L.Pop(2)
	if errVal != lua.LNil {
		if s := strings.TrimSpace(lua.LVAsString(errVal)); s != "" {
			return nil, errors.New(s)
		}
	}
	if retVal == lua.LNil {
		return nil, nil
	}
	tbl, ok := retVal.(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("search must return a table, got %s", retVal.Type().String())
	}
	max := m.cfg.MaxResults
	n := tbl.Len()
	if n > max {
		n = max
	}
	for i := 1; i <= n; i++ {
		row := tbl.RawGetInt(i)
		rt, ok := row.(*lua.LTable)
		if !ok {
			continue
		}
		hash := strings.ToUpper(strings.TrimSpace(luaString(L.GetField(rt, "info_hash"))))
		if !validInfoHash(hash) {
			continue
		}
		name := strings.TrimSpace(luaString(L.GetField(rt, "name")))
		if name == "" {
			name = hash
		}
		r := Result{
			InfoHash: hash,
			Name:     name,
			Size:     luaInt64(L.GetField(rt, "size")),
			Seeders:  int(luaInt64(L.GetField(rt, "seeders"))),
			Leechers: int(luaInt64(L.GetField(rt, "leechers"))),
			Added:    luaInt64(L.GetField(rt, "added")),
			Category: int(luaInt64(L.GetField(rt, "category"))),
			NumFiles: int(luaInt64(L.GetField(rt, "num_files"))),
			Status:   strings.TrimSpace(luaString(L.GetField(rt, "status"))),
		}
		items = append(items, r)
	}
	return items, nil
}

func newSandboxState() *lua.LState {
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	// 仅开放基础、表、字符串与数学库；不开放 io/os/debug/package/channel。
	open := []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
		{lua.CoroutineLibName, lua.OpenCoroutine},
	}
	for _, l := range open {
		L.Push(L.NewFunction(l.fn))
		L.Push(lua.LString(l.name))
		L.Call(1, 0)
	}
	// 去掉 base 库中能读写文件或动态加载代码的函数。
	for _, name := range []string{"dofile", "loadfile", "load", "loadstring", "require", "module", "newproxy"} {
		L.SetGlobal(name, lua.LNil)
	}
	return L
}

func (m *Manager) installAPI(L *lua.LState, ctx context.Context) {
	httpTbl := L.NewTable()
	L.SetField(httpTbl, "get", L.NewFunction(func(L *lua.LState) int {
		return m.luaHTTP(L, ctx, http.MethodGet, "", 2)
	}))
	L.SetField(httpTbl, "post", L.NewFunction(func(L *lua.LState) int {
		return m.luaHTTP(L, ctx, http.MethodPost, L.OptString(2, ""), 3)
	}))
	L.SetGlobal("http", httpTbl)

	jsonTbl := L.NewTable()
	L.SetField(jsonTbl, "decode", L.NewFunction(func(L *lua.LState) int {
		var v any
		dec := json.NewDecoder(strings.NewReader(L.CheckString(1)))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(goToLua(L, v))
		return 1
	}))
	L.SetField(jsonTbl, "encode", L.NewFunction(func(L *lua.LState) int {
		b, err := json.Marshal(luaToGo(L.Get(1)))
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(string(b)))
		return 1
	}))
	L.SetGlobal("json", jsonTbl)

	urlTbl := L.NewTable()
	L.SetField(urlTbl, "escape", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString(url.QueryEscape(L.CheckString(1))))
		return 1
	}))
	L.SetField(urlTbl, "unescape", L.NewFunction(func(L *lua.LState) int {
		s, err := url.QueryUnescape(L.CheckString(1))
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(s))
		return 1
	}))
	L.SetGlobal("url", urlTbl)

	logFn := func(level string) lua.LGFunction {
		return func(L *lua.LState) int {
			parts := make([]string, 0, L.GetTop())
			for i := 1; i <= L.GetTop(); i++ {
				parts = append(parts, lua.LVAsString(L.Get(i)))
			}
			m.logger.Printf("plugin[%s]: %s", level, strings.Join(parts, " "))
			return 0
		}
	}
	logTbl := L.NewTable()
	L.SetField(logTbl, "info", L.NewFunction(logFn("info")))
	L.SetField(logTbl, "warn", L.NewFunction(logFn("warn")))
	L.SetField(logTbl, "error", L.NewFunction(logFn("error")))
	L.SetGlobal("log", logTbl)
	L.SetGlobal("print", L.NewFunction(logFn("info")))
}

// luaHTTP 实现 http.get(url, opts) 与 http.post(url, body, opts)。
// opts 在 Lua 栈上的索引由 optsIdx 指定。
func (m *Manager) luaHTTP(L *lua.LState, ctx context.Context, method, body string, optsIdx int) int {
	rawURL := strings.TrimSpace(L.CheckString(1))
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		L.Push(lua.LNil)
		L.Push(lua.LString("invalid http url"))
		return 2
	}
	reqCtx := ctx
	var cancel context.CancelFunc
	if _, ok := ctx.Deadline(); !ok {
		reqCtx, cancel = context.WithTimeout(ctx, defaultHTTPTimeout)
		defer cancel()
	}
	if opts, ok := L.Get(optsIdx).(*lua.LTable); ok {
		if v := L.GetField(opts, "timeout"); v != lua.LNil {
			if secs, ok := luaToFloat(v); ok && secs > 0 {
				reqCtx, cancel = context.WithTimeout(ctx, time.Duration(secs*float64(time.Second)))
				defer cancel()
			}
		}
		req, err := http.NewRequestWithContext(reqCtx, method, rawURL, strings.NewReader(body))
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		if hv := L.GetField(opts, "headers"); hv != lua.LNil {
			if ht, ok := hv.(*lua.LTable); ok {
				ht.ForEach(func(k, v lua.LValue) {
					req.Header.Set(lua.LVAsString(k), lua.LVAsString(v))
				})
			}
		}
		return m.doLuaHTTP(L, req)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, rawURL, strings.NewReader(body))
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	return m.doLuaHTTP(L, req)
}

func (m *Manager) doLuaHTTP(L *lua.LState, req *http.Request) int {
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "LetGo-Search/1.0")
	}
	resp, err := m.client.Do(req)
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	if len(raw) > maxBodyBytes {
		L.Push(lua.LNil)
		L.Push(lua.LString("response body exceeds 8 MiB"))
		return 2
	}
	tbl := L.NewTable()
	L.SetField(tbl, "status", lua.LNumber(resp.StatusCode))
	L.SetField(tbl, "body", lua.LString(raw))
	headers := L.NewTable()
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			L.SetField(headers, k, lua.LString(strings.Join(vals, ", ")))
		}
	}
	L.SetField(tbl, "headers", headers)
	L.Push(tbl)
	return 1
}

func goToLua(L *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(x)
	case string:
		return lua.LString(x)
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return lua.LNumber(n)
		}
		if f, err := x.Float64(); err == nil {
			return lua.LNumber(f)
		}
		return lua.LString(x.String())
	case float64:
		return lua.LNumber(x)
	case float32:
		return lua.LNumber(x)
	case int:
		return lua.LNumber(x)
	case int64:
		return lua.LNumber(x)
	case []any:
		t := L.NewTable()
		for i, item := range x {
			t.RawSetInt(i+1, goToLua(L, item))
		}
		return t
	case map[string]any:
		t := L.NewTable()
		for k, item := range x {
			t.RawSetString(k, goToLua(L, item))
		}
		return t
	default:
		return lua.LString(fmt.Sprint(x))
	}
}

func luaToGo(v lua.LValue) any {
	switch x := v.(type) {
	case *lua.LNilType:
		return nil
	case lua.LBool:
		return bool(x)
	case lua.LString:
		return string(x)
	case lua.LNumber:
		return float64(x)
	case *lua.LTable:
		// 判断是否为连续 1..n 的数组。
		n := x.Len()
		isArray := n > 0
		if isArray {
			count := 0
			x.ForEach(func(k, _ lua.LValue) {
				count++
				if kn, ok := k.(lua.LNumber); !ok || float64(kn) != float64(int(kn)) || int(kn) < 1 || int(kn) > n {
					isArray = false
				}
			})
			if count != n {
				isArray = false
			}
		}
		if isArray {
			out := make([]any, 0, n)
			for i := 1; i <= n; i++ {
				out = append(out, luaToGo(x.RawGetInt(i)))
			}
			return out
		}
		out := make(map[string]any)
		x.ForEach(func(k, val lua.LValue) {
			out[lua.LVAsString(k)] = luaToGo(val)
		})
		return out
	default:
		return lua.LVAsString(v)
	}
}

func luaString(v lua.LValue) string {
	if v == lua.LNil {
		return ""
	}
	return lua.LVAsString(v)
}

func luaInt64(v lua.LValue) int64 {
	switch x := v.(type) {
	case lua.LNumber:
		return int64(x)
	case lua.LString:
		var n int64
		fmt.Sscanf(strings.TrimSpace(string(x)), "%d", &n)
		return n
	default:
		return 0
	}
}

func luaToInt(v lua.LValue) (int, bool) {
	switch x := v.(type) {
	case lua.LNumber:
		return int(x), true
	case lua.LString:
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(string(x)), "%d", &n); err == nil {
			return n, true
		}
	case lua.LBool:
		if x {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func luaToFloat(v lua.LValue) (float64, bool) {
	switch x := v.(type) {
	case lua.LNumber:
		return float64(x), true
	case lua.LString:
		var f float64
		if _, err := fmt.Sscanf(strings.TrimSpace(string(x)), "%g", &f); err == nil {
			return f, true
		}
	}
	return 0, false
}

func validInfoHash(s string) bool {
	if len(s) != 40 {
		return false
	}
	zero := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c >= 'A' && c <= 'F':
		default:
			return false
		}
		if c != '0' {
			zero = false
		}
	}
	return !zero
}

// resolvePluginFile 校验并归一管理操作使用的规范插件文件名（单个 .lua 文件）。
func resolvePluginFile(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New("插件文件名不能为空")
	}
	if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return "", errors.New("插件文件名非法")
	}
	if name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return "", errors.New("插件文件名非法")
	}
	if strings.HasSuffix(strings.ToLower(name), ".disabled") {
		return "", errors.New("插件文件名非法")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".lua") {
		return "", errors.New("插件文件必须以 .lua 结尾")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`:*?"<>|`, r) {
			return "", errors.New("插件文件名包含非法字符")
		}
	}
	return name, nil
}

// pluginZipName 从 zip 条目路径中提取安全的单段 .lua 文件名；非 .lua 条目返回空串。
func pluginZipName(raw string) (string, error) {
	norm := strings.ReplaceAll(raw, `\`, "/")
	base := path.Base(norm)
	if !strings.EqualFold(path.Ext(base), ".lua") {
		return "", nil
	}
	base = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		switch r {
		case ':', '*', '?', '"', '<', '>', '|', '/', '\\':
			return -1
		}
		return r
	}, base)
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == ".." || strings.HasPrefix(base, ".") {
		return "", fmt.Errorf("插件文件名非法: %q", raw)
	}
	if _, err := resolvePluginFile(base); err != nil {
		return "", fmt.Errorf("插件文件名非法 %q: %w", raw, err)
	}
	return base, nil
}

// ImportZip 校验并安装本地 zip 中的全部 .lua 插件文件，返回已导入的规范文件名。
// zip 可以包含目录结构，但插件会被平铺安装到插件目录；同名插件会被覆盖并重新启用。
func (m *Manager) ImportZip(data []byte) ([]string, error) {
	if m.cfg.Dir == "" {
		return nil, errors.New("plugin: empty dir")
	}
	if len(data) == 0 {
		return nil, errors.New("插件 ZIP 为空")
	}
	if len(data) > maxPluginZipBytes {
		return nil, fmt.Errorf("插件 ZIP 不能超过 %d MiB", maxPluginZipBytes>>20)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("解析插件 ZIP 失败: %w", err)
	}
	files := make(map[string][]byte)
	total := 0
	entryCount := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("插件 ZIP 不允许符号链接: %s", f.Name)
		}
		name, nerr := pluginZipName(f.Name)
		if nerr != nil {
			return nil, nerr
		}
		if name == "" {
			continue
		}
		if _, dup := files[name]; dup {
			return nil, fmt.Errorf("ZIP 中存在重名插件: %s", name)
		}
		entryCount++
		if entryCount > maxPluginZipEntries {
			return nil, fmt.Errorf("插件 ZIP 文件数超过上限 %d", maxPluginZipEntries)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("打开 ZIP 条目 %s 失败: %w", f.Name, err)
		}
		src, rerr := io.ReadAll(io.LimitReader(rc, maxPluginLuaBytes+1))
		_ = rc.Close()
		if rerr != nil {
			return nil, fmt.Errorf("读取 ZIP 条目 %s 失败: %w", f.Name, rerr)
		}
		if len(src) > maxPluginLuaBytes {
			return nil, fmt.Errorf("插件文件 %s 超过 %d KiB 上限", name, maxPluginLuaBytes>>10)
		}
		total += len(src)
		if total > maxPluginTotalBytes {
			return nil, fmt.Errorf("插件 ZIP 解压内容超过 %d MiB 上限", maxPluginTotalBytes>>20)
		}
		fallbackID := strings.TrimSuffix(name, filepath.Ext(name))
		if _, _, err := m.compileSource(name, fallbackID, src); err != nil {
			return nil, fmt.Errorf("插件 %s 无效: %w", name, err)
		}
		files[name] = src
	}
	if len(files) == 0 {
		return nil, errors.New("ZIP 中没有 .lua 插件文件")
	}
	if err := os.MkdirAll(m.cfg.Dir, 0o755); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	type pendingWrite struct {
		tmp    string
		target string
	}
	writes := make([]pendingWrite, 0, len(names))
	cleanup := func() {
		for _, w := range writes {
			_ = os.Remove(w.tmp)
		}
	}
	for _, name := range names {
		tmp, err := os.CreateTemp(m.cfg.Dir, ".plugin-import-*.tmp")
		if err != nil {
			cleanup()
			return nil, err
		}
		tmpName := tmp.Name()
		_, werr := tmp.Write(files[name])
		cerr := tmp.Close()
		if werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = os.Chmod(tmpName, 0o644)
		}
		if werr != nil {
			_ = os.Remove(tmpName)
			cleanup()
			return nil, werr
		}
		writes = append(writes, pendingWrite{tmp: tmpName, target: filepath.Join(m.cfg.Dir, name)})
	}
	for i, w := range writes {
		if err := os.Rename(w.tmp, w.target); err != nil {
			for _, rest := range writes[i:] {
				_ = os.Remove(rest.tmp)
			}
			return nil, err
		}
		_ = os.Remove(w.target + ".disabled")
	}
	m.Reload()
	return names, nil
}

// SetEnabled 启用或停用指定插件（通过 .lua.disabled 后缀切换）。重复设置幂等。
func (m *Manager) SetEnabled(raw string, enabled bool) error {
	if m.cfg.Dir == "" {
		return errors.New("plugin: empty dir")
	}
	name, err := resolvePluginFile(raw)
	if err != nil {
		return err
	}
	enabledPath := filepath.Join(m.cfg.Dir, name)
	disabledPath := enabledPath + ".disabled"
	src, dst := enabledPath, disabledPath
	if enabled {
		src, dst = disabledPath, enabledPath
	}
	if _, err := os.Stat(src); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if _, err2 := os.Stat(dst); err2 == nil {
				return nil
			}
			return fmt.Errorf("插件不存在: %s", name)
		}
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("目标插件文件已存在: %s", filepath.Base(dst))
	}
	if err := os.Rename(src, dst); err != nil {
		return err
	}
	m.Reload()
	return nil
}

// Delete 删除指定插件（无论当前启用还是停用）。
func (m *Manager) Delete(raw string) error {
	if m.cfg.Dir == "" {
		return errors.New("plugin: empty dir")
	}
	name, err := resolvePluginFile(raw)
	if err != nil {
		return err
	}
	paths := []string{filepath.Join(m.cfg.Dir, name), filepath.Join(m.cfg.Dir, name) + ".disabled"}
	removed := false
	for _, p := range paths {
		if err := os.Remove(p); err == nil {
			removed = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if !removed {
		return fmt.Errorf("插件不存在: %s", name)
	}
	m.Reload()
	return nil
}

// BuiltinApibay 返回内嵌的 apibay.lua 内容。
func BuiltinApibay() []byte { return append([]byte(nil), builtinApibay...) }

// EnsureBuiltin 在插件目录不存在时创建目录并写入内置 apibay.lua；
// 目录已存在时不覆盖或新增任何文件。
func EnsureBuiltin(dir string) error {
	if dir == "" {
		return errors.New("plugin: empty dir")
	}
	if _, err := os.Stat(dir); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "apibay.lua")
	if err := os.WriteFile(path, builtinApibay, 0o644); err != nil {
		return err
	}
	return nil
}
