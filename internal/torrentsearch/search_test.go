// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package torrentsearch

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"letgo/internal/api"
	"letgo/internal/engineinfo"
	addrpkg "letgo/internal/rpc/addr"
)

func writeDiscovery(t *testing.T, dir, addr, token string) {
	t.Helper()
	info := engineinfo.Info{
		Version:   engineinfo.Version,
		Addr:      addr,
		Token:     token,
		Transport: "http",
		PID:       123,
		ConfigDir: dir,
	}
	if err := engineinfo.WriteNamed(dir, engineinfo.SearchFileName, info); err != nil {
		t.Fatalf("write discovery: %v", err)
	}
}

func startInternalServer(t *testing.T, handler http.Handler) (addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return "tcp:" + ln.Addr().String()
}

func TestDiscoverySearchSuccessAndRequestFormat(t *testing.T) {
	dir := t.TempDir()
	var gotAuth, gotPath, gotMethod string
	var gotReq searchRequest
	addr := startInternalServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotMethod = r.Method
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotReq)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(api.SearchTorrentsResult{Results: []api.TorrentSearchItem{
			{InfoHash: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", Name: "item", Magnet: "magnet:?xt=urn:btih:" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", Seeders: 5, Source: "dht"},
		}})
	}))
	writeDiscovery(t, dir, addr, "secret-token")

	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: 100 * time.Millisecond})
	defer c.Close()
	items, err := c.Search(context.Background(), "  ubuntu 桌面 ", 200)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if gotAuth != "Bearer secret-token" || gotPath != "/internal/search" || gotMethod != http.MethodPost {
		t.Fatalf("request mismatch auth=%q path=%q method=%q", gotAuth, gotPath, gotMethod)
	}
	if gotReq.Query != "ubuntu 桌面" || gotReq.Category != 200 || gotReq.Page != 1 || gotReq.PageSize != 200 {
		t.Fatalf("request body mismatch: %+v", gotReq)
	}
	if len(items) != 1 || items[0].Name != "item" || items[0].Seeders != 5 {
		t.Fatalf("items=%+v", items)
	}
}

func TestDiscoveryMissingWaitsThenErrors(t *testing.T) {
	dir := t.TempDir()
	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: 80 * time.Millisecond})
	start := time.Now()
	_, err := c.Search(context.Background(), "ubuntu", 0)
	elapsed := time.Since(start)
	if err == nil || !errors.Is(err, ErrSearchNotStarted) {
		t.Fatalf("want ErrSearchNotStarted, got %v", err)
	}
	if !strings.Contains(err.Error(), "实验室") {
		t.Fatalf("error message should hint lab switch: %v", err)
	}
	if elapsed < 60*time.Millisecond {
		t.Fatalf("should wait for discovery file, elapsed=%s", elapsed)
	}
	// 空配置目录立即报错。
	c2 := NewDiscoveryClient(DiscoveryConfig{})
	if _, err := c2.Search(context.Background(), "ubuntu", 0); !errors.Is(err, ErrSearchNotStarted) {
		t.Fatalf("empty config dir error=%v", err)
	}
}

func TestDiscoveryWaitsForFileToAppear(t *testing.T) {
	dir := t.TempDir()
	addr := startInternalServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(api.SearchTorrentsResult{Results: []api.TorrentSearchItem{{Name: "ok"}}})
	}))
	go func() {
		time.Sleep(40 * time.Millisecond)
		_ = engineinfo.WriteNamed(dir, engineinfo.SearchFileName, engineinfo.Info{
			Version: engineinfo.Version, Addr: addr, Token: "tok", Transport: "http",
		})
	}()
	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: time.Second})
	defer c.Close()
	items, err := c.Search(context.Background(), "ubuntu", 0)
	if err != nil || len(items) != 1 || items[0].Name != "ok" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestDiscoveryAuthAndServerErrors(t *testing.T) {
	dir := t.TempDir()
	status := atomic.Int32{}
	status.Store(http.StatusUnauthorized)
	body := atomic.Value{}
	body.Store(`{"error":"unauthorized"}`)
	addr := startInternalServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(status.Load()))
		_, _ = io.WriteString(w, body.Load().(string))
	}))
	writeDiscovery(t, dir, addr, "bad-token")
	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: 50 * time.Millisecond})
	defer c.Close()

	if _, err := c.Search(context.Background(), "ubuntu", 0); err == nil || !strings.Contains(err.Error(), "鉴权") {
		t.Fatalf("401 error=%v", err)
	}
	status.Store(http.StatusInternalServerError)
	body.Store(`{"error":"boom"}`)
	if _, err := c.Search(context.Background(), "ubuntu", 0); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("500 error=%v", err)
	}
	status.Store(http.StatusTooManyRequests)
	body.Store(`rate limited`)
	if _, err := c.Search(context.Background(), "ubuntu", 0); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("429 error=%v", err)
	}
	status.Store(http.StatusOK)
	body.Store(`<html>not json</html>`)
	if _, err := c.Search(context.Background(), "ubuntu", 0); err == nil || !strings.Contains(err.Error(), "解析") {
		t.Fatalf("malformed body error=%v", err)
	}
}

func TestDiscoveryReconnectsWhenFileChanges(t *testing.T) {
	dir := t.TempDir()
	handler := func(hits *atomic.Int32, name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			_ = json.NewEncoder(w).Encode(api.SearchTorrentsResult{Results: []api.TorrentSearchItem{{Name: name}}})
		})
	}
	var hits1, hits2 atomic.Int32
	addr1 := startInternalServer(t, handler(&hits1, "one"))
	addr2 := startInternalServer(t, handler(&hits2, "two"))
	writeDiscovery(t, dir, addr1, "token1")
	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: 100 * time.Millisecond})
	defer c.Close()

	items, err := c.Search(context.Background(), "x", 0)
	if err != nil || items[0].Name != "one" || hits1.Load() != 1 {
		t.Fatalf("first search: items=%+v err=%v hits1=%d", items, err, hits1.Load())
	}
	writeDiscovery(t, dir, addr2, "token2")
	items, err = c.Search(context.Background(), "x", 0)
	if err != nil || items[0].Name != "two" || hits2.Load() != 1 || hits1.Load() != 1 {
		t.Fatalf("second search: items=%+v err=%v hits1=%d hits2=%d", items, err, hits1.Load(), hits2.Load())
	}
}

func TestDiscoveryValidationWithoutNetwork(t *testing.T) {
	c := NewDiscoveryClient(DiscoveryConfig{})
	if _, err := c.Search(context.Background(), "   ", 0); err == nil {
		t.Fatal("empty query should fail")
	}
	for _, cat := range []int{-1, 500, 999} {
		if _, err := c.Search(context.Background(), "ubuntu", cat); err == nil {
			t.Fatalf("category %d should be rejected", cat)
		}
	}
}

func TestDiscoveryConnectionRefused(t *testing.T) {
	dir := t.TempDir()
	// 构造一个监听后立刻关闭的地址，确保连接被拒绝。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := "tcp:" + ln.Addr().String()
	_ = ln.Close()
	writeDiscovery(t, dir, addr, "token")
	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: 50 * time.Millisecond, ClientTimeout: time.Second})
	defer c.Close()
	if _, err := c.Search(context.Background(), "ubuntu", 0); err == nil || !strings.Contains(err.Error(), "搜索") {
		t.Fatalf("refused error=%v", err)
	}
}

func TestDiscoveryUnixSocket(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	dir := t.TempDir()
	sock := filepath.Join(dir, "search.sock")
	ln, cleanup, err := addrpkg.Listen(addrpkg.Addr{Network: "unix", Address: sock})
	if err != nil {
		t.Skipf("unix socket unavailable: %v", err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(api.SearchTorrentsResult{Results: []api.TorrentSearchItem{{Name: "unix"}}})
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		cleanup()
	})
	writeDiscovery(t, dir, "unix:"+sock, "tok")
	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: 100 * time.Millisecond})
	defer c.Close()
	items, err := c.Search(context.Background(), "ubuntu", 0)
	if err != nil || len(items) != 1 || items[0].Name != "unix" {
		t.Fatalf("unix search items=%+v err=%v", items, err)
	}
}

func TestDiscoveryPluginManagementMethods(t *testing.T) {
	dir := t.TempDir()
	type requestRecord struct {
		method, path, auth string
	}
	var got []requestRecord
	plugin := api.SearchPlugin{
		File: "demo.lua", ID: "demo", Name: "Demo", Version: "1.0", Description: "d",
		Categories: []int{0, 200}, Enabled: true, Error: "",
	}
	addr := startInternalServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, requestRecord{r.Method, r.URL.Path, r.Header.Get("Authorization")})
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/plugins":
			if r.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			_ = json.NewEncoder(w).Encode(api.SearchPluginsResult{Plugins: []api.SearchPlugin{plugin}})
		case "/internal/plugins/reload":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "plugins": []api.SearchPlugin{plugin}})
		case "/internal/plugins/enable":
			var req api.SearchPluginSetEnabledParams
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.File != "demo.lua" || req.Enabled {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"bad enable"}`)
				return
			}
			plugin.Enabled = false
			_ = json.NewEncoder(w).Encode(api.SearchPluginsResult{Plugins: []api.SearchPlugin{plugin}})
		case "/internal/plugins/delete":
			var req api.SearchPluginFileParams
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.File != "demo.lua" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(api.SearchPluginsResult{Plugins: []api.SearchPlugin{}})
		case "/internal/plugins/import":
			var req api.SearchPluginImportZipParams
			_ = json.NewDecoder(r.Body).Decode(&req)
			if string(req.Data) != "PK-zip-bytes" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"bad zip"}`)
				return
			}
			_ = json.NewEncoder(w).Encode(api.SearchPluginImportZipResult{
				Imported: []string{"demo.lua"},
				Plugins:  []api.SearchPlugin{plugin},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	writeDiscovery(t, dir, addr, "plugin-token")
	c := NewDiscoveryClient(DiscoveryConfig{ConfigDir: dir, WaitTimeout: 100 * time.Millisecond})
	defer c.Close()
	ctx := context.Background()

	list, err := c.ListPlugins(ctx)
	if err != nil || len(list) != 1 || list[0].File != "demo.lua" || !list[0].Enabled {
		t.Fatalf("ListPlugins=%+v err=%v", list, err)
	}
	reloaded, err := c.ReloadPlugins(ctx)
	if err != nil || len(reloaded) != 1 {
		t.Fatalf("ReloadPlugins=%+v err=%v", reloaded, err)
	}
	disabled, err := c.SetPluginEnabled(ctx, "demo.lua", false)
	if err != nil || len(disabled) != 1 || disabled[0].Enabled {
		t.Fatalf("SetPluginEnabled=%+v err=%v", disabled, err)
	}
	deleted, err := c.DeletePlugin(ctx, "demo.lua")
	if err != nil || len(deleted) != 0 {
		t.Fatalf("DeletePlugin=%+v err=%v", deleted, err)
	}
	imported, err := c.ImportPluginZip(ctx, []byte("PK-zip-bytes"))
	if err != nil || len(imported.Imported) != 1 || imported.Imported[0] != "demo.lua" || len(imported.Plugins) != 1 {
		t.Fatalf("ImportPluginZip=%+v err=%v", imported, err)
	}
	if _, err := c.ImportPluginZip(ctx, []byte("bad")); err == nil || !strings.Contains(err.Error(), "bad zip") {
		t.Fatalf("import error=%v", err)
	}
	wantPaths := []string{
		"GET /internal/plugins",
		"POST /internal/plugins/reload",
		"POST /internal/plugins/enable",
		"POST /internal/plugins/delete",
		"POST /internal/plugins/import",
		"POST /internal/plugins/import",
	}
	if len(got) != len(wantPaths) {
		t.Fatalf("requests=%+v", got)
	}
	for i, rec := range got {
		if rec.method+" "+rec.path != wantPaths[i] || rec.auth != "Bearer plugin-token" {
			t.Fatalf("request %d=%+v want %s", i, rec, wantPaths[i])
		}
	}
}
