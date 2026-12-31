// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"letgo/internal/api"
	"letgo/internal/engineinfo"
	"letgo/internal/search/feeds"
	"letgo/internal/search/metadata"
	"letgo/internal/search/store"
)

const (
	hashA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hashB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	hashC = "cccccccccccccccccccccccccccccccccccccccc"
	hashD = "dddddddddddddddddddddddddddddddddddddddd"
	hashE = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	hashF = "ffffffffffffffffffffffffffffffffffffffff"
)

func quietLogger() *log.Logger { return log.New(io.Discard, "", 0) }

func testConfig(t *testing.T) Config {
	t.Helper()
	dir := t.TempDir()
	cfg := DefaultConfig(dir)
	cfg.CrawlerEnabled = false
	cfg.FeedsEnabled = false
	cfg.PluginDir = filepath.Join(dir, "search-plugins")
	cfg.Trackers = []string{"udp://tracker.example:1337/announce"}
	return cfg
}

func writePlugin(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seedLocal(t *testing.T, svc *Service) {
	t.Helper()
	rows := []store.Torrent{
		{InfoHash: hashA, Name: "Romaji Title", TotalSize: 1000, FileCount: 2, CreatedAt: 100, Files: []store.File{{Path: "a.mkv", Size: 1000}}},
		{InfoHash: hashB, Name: "ubuntu desktop iso", TotalSize: 2000, FileCount: 1, CreatedAt: 200},
		// 内容审察已移除：任何标题都应正常入库并可被搜索。
		{InfoHash: hashD, Name: "adult content 1080p", TotalSize: 3000, FileCount: 1, CreatedAt: 300},
	}
	for _, r := range rows {
		if err := svc.Store().Upsert(r); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := svc.Store().SetAlias(hashA, "地狱占星师 合集"); err != nil || !ok {
		t.Fatalf("SetAlias ok=%v err=%v", ok, err)
	}
}

const testPluginSrc = `
plugin = { id = "testp", name = "Test Plugin", version = "1.0.0", categories = {0, 200} }
function search(query, opts)
  return {
    { info_hash = "` + hashA + `", name = "plugin A", size = 111, seeders = 50, leechers = 2, added = 10, category = opts.category, num_files = 3, status = "ok" },
    { info_hash = "` + hashC + `", name = "plugin C " .. query, size = 222, seeders = 50, added = 20, category = opts.category },
    { info_hash = "` + hashE + `", name = "plugin E", size = 333, seeders = 10, added = 500, category = opts.category },
  }
end
`

func newTestService(t *testing.T) *Service {
	t.Helper()
	cfg := testConfig(t)
	svc, err := New(cfg, quietLogger())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { svc.Close() })
	return svc
}

func TestSearchAggregationDedupSortAndCategoryRules(t *testing.T) {
	svc := newTestService(t)
	seedLocal(t, svc)
	writePlugin(t, svc.Config().PluginDir, "testp.lua", testPluginSrc)

	// category == 0：合并本地索引与插件（空查询同时返回本地最新记录）。
	results, err := svc.Search(context.Background(), "", 0, 1, 200)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 5 {
		t.Fatalf("want 5 merged results, got %d: %+v", len(results), results)
	}
	names := make([]string, len(results))
	for i, r := range results {
		names[i] = r.Name
	}
	wantNames := []string{"plugin C", "plugin A", "plugin E", "adult content 1080p", "ubuntu desktop iso"}
	if strings.Join(names, "|") != strings.Join(wantNames, "|") {
		t.Fatalf("order mismatch: got %v want %v", names, wantNames)
	}
	// 重复的 hashA 保留 seeders 更高的插件结果（覆盖本地 seeders=0）。
	aItem := results[1]
	if aItem.InfoHash != strings.ToUpper(hashA) || aItem.Name != "plugin A" || aItem.Seeders != 50 || aItem.Size != 111 || aItem.NumFiles != 3 || aItem.Status != "ok" {
		t.Fatalf("dedup winner mismatch: %+v", aItem)
	}
	if !strings.Contains(aItem.Magnet, "xt=urn:btih:"+strings.ToUpper(hashA)) ||
		!strings.Contains(aItem.Magnet, "tr=udp%3A%2F%2Ftracker.example%3A1337%2Fannounce") ||
		!strings.Contains(aItem.Magnet, "dn=plugin+A") {
		t.Fatalf("magnet malformed: %s", aItem.Magnet)
	}
	localItem := results[3]
	if localItem.InfoHash != strings.ToUpper(hashD) || localItem.Source != "dht" || localItem.Seeders != 0 || localItem.Category != 0 {
		t.Fatalf("local item mismatch: %+v", localItem)
	}
	first := results[0]
	if first.InfoHash != strings.ToUpper(hashC) || first.Seeders != 50 || first.Added != 20 || first.Source != "Test Plugin" || first.Category != 0 {
		t.Fatalf("first item mismatch: %+v", first)
	}

	// 查询词透传给插件。
	queryResults, err := svc.Search(context.Background(), "ubuntu", 0, 1, 200)
	if err != nil {
		t.Fatalf("Search query: %v", err)
	}
	if len(queryResults) != 4 || queryResults[0].Name != "plugin C ubuntu" || queryResults[3].Name != "ubuntu desktop iso" {
		t.Fatalf("query results mismatch: %+v", queryResults)
	}

	// category != 0：只查询插件，本地索引不参与。
	catResults, err := svc.Search(context.Background(), "ubuntu", 200, 1, 200)
	if err != nil {
		t.Fatalf("Search category: %v", err)
	}
	if len(catResults) != 3 {
		t.Fatalf("want 3 plugin-only results, got %d: %+v", len(catResults), catResults)
	}
	for _, r := range catResults {
		if r.Category != 200 || r.Source != "Test Plugin" {
			t.Fatalf("category search returned non-plugin item: %+v", r)
		}
	}
}

func TestSearchLocalAliasDisplayAndNoContentFiltering(t *testing.T) {
	svc := newTestService(t)
	seedLocal(t, svc)
	results, err := svc.Search(context.Background(), "地狱占星师", 0, 1, 200)
	if err != nil || len(results) != 1 {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	r := results[0]
	if r.InfoHash != strings.ToUpper(hashA) || r.Name != "地狱占星师 合集" || r.Source != "dht" || r.NumFiles != 2 || r.Size != 1000 || r.Added != 100 {
		t.Fatalf("local result mismatch: %+v", r)
	}
	// 成人标题未被过滤。
	res, err := svc.Search(context.Background(), "adult", 0, 1, 200)
	if err != nil || len(res) != 1 || res[0].Name != "adult content 1080p" {
		t.Fatalf("adult result should not be filtered: %+v err=%v", res, err)
	}
}

func TestSearchPluginFailureIsIsolated(t *testing.T) {
	svc := newTestService(t)
	seedLocal(t, svc)
	writePlugin(t, svc.Config().PluginDir, "good.lua", testPluginSrc)
	writePlugin(t, svc.Config().PluginDir, "bad.lua", `
plugin = { id = "bad", name = "Bad" }
function search(query, opts) error("boom") end
`)
	results, err := svc.Search(context.Background(), "ubuntu", 0, 1, 200)
	if err != nil {
		t.Fatalf("Search should not fail: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("good plugin/local results should still be returned")
	}
	if st := svc.Stats(context.Background()); st.Plugins.Errors == 0 {
		t.Fatalf("plugin error stat not incremented: %+v", st.Plugins)
	}
}

func TestHTTPHandlerAuthSearchStatsReload(t *testing.T) {
	svc := newTestService(t)
	seedLocal(t, svc)
	writePlugin(t, svc.Config().PluginDir, "testp.lua", testPluginSrc)
	handler := svc.Handler("secret-token")

	do := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodPost, "/internal/search", "", `{}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d", rec.Code)
	}
	if rec := do(http.MethodPost, "/internal/search", "wrong", `{}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status=%d", rec.Code)
	}
	if rec := do(http.MethodGet, "/internal/healthz", "secret-token", ""); rec.Code != http.StatusOK {
		t.Fatalf("healthz status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec := do(http.MethodPost, "/internal/search", "secret-token", `{"query":"ubuntu","category":0,"page":1,"page_size":10}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sr api.SearchTorrentsResult
	if err := json.Unmarshal(rec.Body.Bytes(), &sr); err != nil {
		t.Fatalf("decode search: %v", err)
	}
	if len(sr.Results) == 0 {
		t.Fatal("expected search results")
	}

	if rec := do(http.MethodGet, "/internal/search", "secret-token", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET search status=%d", rec.Code)
	}
	if rec := do(http.MethodPost, "/internal/search", "secret-token", `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad body status=%d", rec.Code)
	}
	if rec := do(http.MethodGet, "/internal/unknown", "secret-token", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown path status=%d", rec.Code)
	}

	rec = do(http.MethodGet, "/internal/stats", "secret-token", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("stats status=%d body=%s", rec.Code, rec.Body.String())
	}
	var stats Stats
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	if stats.Index.Count != 3 || stats.Crawler.Enabled || stats.Search.Requests < 1 || stats.Plugins.Searches < 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	rec = do(http.MethodPost, "/internal/plugins/reload", "secret-token", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reload status=%d body=%s", rec.Code, rec.Body.String())
	}
	var rr struct {
		OK      bool `json:"ok"`
		Plugins []struct {
			ID string `json:"id"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rr); err != nil || !rr.OK || len(rr.Plugins) != 1 || rr.Plugins[0].ID != "testp" {
		t.Fatalf("reload response=%s err=%v", rec.Body.String(), err)
	}
}

func TestFilterEndpointAuthValidationAndHotUpdate(t *testing.T) {
	svc := newTestService(t)
	handler := svc.Handler("secret-token")

	do := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodPost, "/internal/filter", "", `{"adult":true}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d", rec.Code)
	}
	if rec := do(http.MethodGet, "/internal/filter", "secret-token", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET filter status=%d", rec.Code)
	}
	if rec := do(http.MethodPost, "/internal/filter", "secret-token", `{bad`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad body status=%d", rec.Code)
	}
	rec := do(http.MethodPost, "/internal/filter", "secret-token", `{"adult":true,"spam":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("filter status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK    bool `json:"ok"`
		Adult bool `json:"adult"`
		Spam  bool `json:"spam"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK || !out.Adult || out.Spam {
		t.Fatalf("filter response=%s err=%v", rec.Body.String(), err)
	}
	if adult, spam := svc.Filter(); !adult || spam {
		t.Fatalf("runtime flags not applied: adult=%v spam=%v", adult, spam)
	}
}

func TestStatsIncludesFeedsCounterShape(t *testing.T) {
	svc := newTestService(t)
	stats := svc.Stats(context.Background())
	raw, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, key := range []string{"index", "crawler", "plugins", "search", "engine_sync"} {
		if !strings.Contains(body, `"`+key+`"`) {
			t.Fatalf("stats missing %q: %s", key, body)
		}
	}
	// feeds 统计结构具备约定的全部计数键。
	st := Stats{Feeds: &feeds.Stats{Polls: 1, Items: 2, Queued: 3, Aliased: 4, Errors: 5, Fetched: 6, TimedOut: 7}}
	rawFeed, _ := json.Marshal(st)
	for _, key := range []string{"polls", "items", "queued", "aliased", "errors", "fetched", "timed_out"} {
		if !strings.Contains(string(rawFeed), `"`+key+`"`) {
			t.Fatalf("feeds stats missing key %q: %s", key, rawFeed)
		}
	}
}

func TestDeriveResourceDefaults(t *testing.T) {
	cases := []struct {
		name                   string
		cpus                   int
		memoryBytes            uint64
		wantSamplers, wantMeta int
		wantFeedWorkers        int
	}{
		{"low-end", 2, 2 << 30, 1, 2, 1},
		{"four-core", 4, 8 << 30, 1, 2, 1},
		{"eight-core", 8, 16 << 30, 2, 2, 1},
		{"high-end", 16, 32 << 30, 4, 4, 2},
		{"unknown-memory-fallback", 4, 0, 1, 2, 1},
		{"tiny-memory-clamped", 32, 256 << 20, 4, 2, 1},
		{"caps", 128, 1 << 40, 4, 16, 8},
	}
	for _, tc := range cases {
		samplers, meta, feed := deriveResourceDefaults(tc.cpus, tc.memoryBytes)
		if samplers != tc.wantSamplers || meta != tc.wantMeta || feed != tc.wantFeedWorkers {
			t.Fatalf("%s: got samplers=%d meta=%d feed=%d, want %d/%d/%d",
				tc.name, samplers, meta, feed, tc.wantSamplers, tc.wantMeta, tc.wantFeedWorkers)
		}
	}
}

func TestLoadConfigDefaultsAndOverrides(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadConfig(dir, "")
	if err != nil {
		t.Fatalf("LoadConfig defaults: %v", err)
	}
	hw := detectHardware()
	wantSamplers, wantMeta, wantFeed := deriveResourceDefaults(hw.CPUs, hw.MemoryBytes)
	if !cfg.CrawlerEnabled || !cfg.FeedsEnabled || !cfg.ScrapeEnabled ||
		cfg.Samplers != wantSamplers || cfg.MetaWorkers != wantMeta ||
		cfg.MetaTimeout != 45*time.Second || cfg.MaxFiles != 50 ||
		cfg.FeedInterval != 30*time.Minute || cfg.FeedWorkers != wantFeed ||
		cfg.FeedMetaTimeout != 90*time.Second ||
		cfg.PluginTimeout != 10*time.Second || cfg.SearchTimeout != 15*time.Second ||
		cfg.PluginMaxResults != 200 || cfg.MaxResults != 200 ||
		!cfg.EngineSyncEnabled || cfg.EngineSyncInterval != 15*time.Second ||
		cfg.FilterAdult || cfg.FilterSpam ||
		len(cfg.Feeds) != 0 || len(cfg.Trackers) == 0 ||
		cfg.FeedKeywordURL != "" || cfg.DBPath != filepath.Join(dir, "search.sqlite") ||
		cfg.PluginDir != filepath.Join(dir, "search-plugins") {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	path := filepath.Join(dir, "search-config.json")
	if err := os.WriteFile(path, []byte(`{
	  "crawler_enabled": false,
	  "dht_port": 6881,
	  "samplers": 2,
	  "meta_workers": 4,
	  "meta_timeout": "30s",
	  "max_files": 10,
	  "scrape_enabled": false,
	  "trackers": [],
	  "feeds_enabled": false,
	  "feeds": [],
	  "feed_keyword_url": "https://example.test/rss?q=%s",
	  "feed_keywords": ["foo", "bar"],
	  "feed_interval": 60,
	  "feed_workers": 1,
	  "feed_meta_timeout": 5,
	  "engine_sync_enabled": false,
	  "engine_sync_interval": "5s",
	  "plugin_dir": "custom-plugins",
	  "plugin_timeout": "2s",
	  "plugin_max_results": 7,
	  "search_timeout": "3s",
	  "max_results": 9,
	  "proxy_url": "http://127.0.0.1:8080",
	  "filter_adult": true,
	  "filter_spam": false
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadConfig(dir, "")
	if err != nil {
		t.Fatalf("LoadConfig overrides: %v", err)
	}
	if cfg.CrawlerEnabled || cfg.DHTPort != 6881 || cfg.Samplers != 2 || cfg.MetaWorkers != 4 ||
		cfg.MetaTimeout != 30*time.Second || cfg.MaxFiles != 10 || cfg.ScrapeEnabled ||
		len(cfg.Trackers) != 0 || cfg.FeedsEnabled || len(cfg.Feeds) != 0 ||
		cfg.FeedKeywordURL != "https://example.test/rss?q=%s" || len(cfg.FeedKeywords) != 2 ||
		cfg.FeedInterval != time.Minute || cfg.FeedWorkers != 1 || cfg.FeedMetaTimeout != 5*time.Second ||
		cfg.EngineSyncEnabled || cfg.EngineSyncInterval != 5*time.Second ||
		cfg.PluginDir != filepath.Join(dir, "custom-plugins") || cfg.PluginTimeout != 2*time.Second ||
		cfg.PluginMaxResults != 7 || cfg.SearchTimeout != 3*time.Second || cfg.MaxResults != 9 ||
		!cfg.FilterAdult || cfg.FilterSpam ||
		cfg.ProxyURL != "http://127.0.0.1:8080" {
		t.Fatalf("overrides mismatch: %+v", cfg)
	}

	if err := os.WriteFile(path, []byte(`{bad json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(dir, ""); err == nil {
		t.Fatal("malformed config should return error")
	}
}

func TestNewRejectsEmptyConfigAndCloseIsIdempotent(t *testing.T) {
	if _, err := New(Config{}, quietLogger()); err == nil {
		t.Fatal("empty config should fail")
	}
	svc := newTestService(t)
	if err := svc.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestStartDisabledPipelineAndClose(t *testing.T) {
	svc := newTestService(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := svc.Start(ctx); err != nil {
		t.Fatalf("second Start should be no-op: %v", err)
	}
	stats := svc.Stats(context.Background())
	raw, _ := json.Marshal(stats)
	if !bytes.Contains(raw, []byte(`"crawler"`)) {
		t.Fatalf("stats=%s", raw)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestOnRecordStoresWithFeedAliasAndNoFiltering(t *testing.T) {
	svc := newTestService(t)
	rss := `<rss><channel><item><title>地狱占星师 发布标题</title>
<nyaa:infoHash>` + hashE + `</nyaa:infoHash></item></channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, rss)
	}))
	defer srv.Close()

	fs := feeds.New(feeds.Config{
		Feeds:  []string{srv.URL},
		Store:  svc.Store(),
		Logger: quietLogger(),
	})
	fs.Poll(context.Background())
	svc.feedSvc = fs
	t.Cleanup(func() { svc.feedSvc = nil })

	svc.onRecord(metadata.Record{
		InfoHash:  hashE,
		Name:      "Romaji Name",
		TotalSize: 4096,
		FileCount: 1,
		Files:     []metadata.File{{Path: "video.mkv", Size: 4096}},
	})
	// 同一 infohash 再次写入应被忽略（不覆盖已存 alias）。
	svc.onRecord(metadata.Record{InfoHash: hashE, Name: "Duplicate", TotalSize: 1})

	res, err := svc.Search(context.Background(), "地狱占星师", 0, 1, 200)
	if err != nil || len(res) != 1 {
		t.Fatalf("Search alias: res=%+v err=%v", res, err)
	}
	if res[0].InfoHash != strings.ToUpper(hashE) || res[0].Name != "地狱占星师 发布标题" || res[0].Size != 4096 || res[0].NumFiles != 1 {
		t.Fatalf("pipeline record mismatch: %+v", res[0])
	}
	stats := svc.Stats(context.Background())
	if stats.Index.Count != 1 || stats.Index.Counters["fetched"] != 2 {
		t.Fatalf("index stats mismatch: %+v", stats.Index)
	}
}

func TestFilterFlagsDropAdultAndSpamOnRecord(t *testing.T) {
	svc := newTestService(t)
	if adult, spam := svc.Filter(); adult || spam {
		t.Fatalf("filters should default to off: adult=%v spam=%v", adult, spam)
	}

	// 默认关闭：成人/垃圾标题照常入库。
	svc.onRecord(metadata.Record{InfoHash: hashA, Name: "adult content 1080p", TotalSize: 1 << 30, FileCount: 1, Files: []metadata.File{{Path: "a.mkv", Size: 1 << 30}}})
	svc.onRecord(metadata.Record{InfoHash: hashB, Name: "movie movie movie movie download", TotalSize: 1 << 30, FileCount: 1})
	if n, _ := svc.Store().Count(context.Background()); n != 2 {
		t.Fatalf("unfiltered records should be stored, count=%d", n)
	}

	// 只开成人过滤：成人丢弃并计数，垃圾仍入库。
	svc.SetFilter(true, false)
	svc.onRecord(metadata.Record{InfoHash: hashC, Name: "Porn Collection 2024", TotalSize: 1 << 30, FileCount: 1})
	svc.onRecord(metadata.Record{InfoHash: hashD, Name: "show show show show tv pack", TotalSize: 1 << 30, FileCount: 1})
	if n, _ := svc.Store().Count(context.Background()); n != 3 {
		t.Fatalf("adult should be dropped but spam kept, count=%d", n)
	}
	st := svc.Stats(context.Background())
	if st.Index.Counters["adult_filtered"] != 1 {
		t.Fatalf("adult_filtered counter=%d, want 1: %+v", st.Index.Counters["adult_filtered"], st.Index.Counters)
	}
	if st.Index.Counters["spam_filtered"] != 0 {
		t.Fatalf("spam_filtered should stay 0 while spam filter is off: %+v", st.Index.Counters)
	}

	// 只开垃圾过滤：成人入库，关键词堆砌丢弃。
	svc.SetFilter(false, true)
	svc.onRecord(metadata.Record{InfoHash: hashE, Name: "hentai bundle vol 3", TotalSize: 1 << 30, FileCount: 1})
	svc.onRecord(metadata.Record{InfoHash: hashF, Name: "game game game game crack pack", TotalSize: 1 << 30, FileCount: 1})
	if n, _ := svc.Store().Count(context.Background()); n != 4 {
		t.Fatalf("adult should be kept while spam filter on, count=%d", n)
	}
	st = svc.Stats(context.Background())
	if st.Index.Counters["spam_filtered"] != 1 {
		t.Fatalf("spam_filtered=%d, want 1: %+v", st.Index.Counters["spam_filtered"], st.Index.Counters)
	}
}

func TestFilterAppliesToFeedAliasTitle(t *testing.T) {
	svc := newTestService(t)
	rss := `<rss><channel><item><title>成人视频 国产自拍合集</title>
<nyaa:infoHash>` + hashA + `</nyaa:infoHash></item></channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, rss)
	}))
	defer srv.Close()

	fs := feeds.New(feeds.Config{
		Feeds:  []string{srv.URL},
		Store:  svc.Store(),
		Logger: quietLogger(),
	})
	fs.Poll(context.Background())
	svc.feedSvc = fs
	t.Cleanup(func() { svc.feedSvc = nil })

	svc.SetFilter(true, true)
	// 元数据名是干净的罗马字标题，但 RSS 发布标题命中成人关键词，应被丢弃。
	svc.onRecord(metadata.Record{InfoHash: hashA, Name: "Innocent Romaji Title", TotalSize: 1 << 30, FileCount: 1, Files: []metadata.File{{Path: "a.mkv", Size: 1 << 30}}})
	if n, _ := svc.Store().Count(context.Background()); n != 0 {
		t.Fatalf("adult alias should be filtered, count=%d", n)
	}
	if st := svc.Stats(context.Background()); st.Index.Counters["adult_filtered"] != 1 {
		t.Fatalf("adult_filtered=%d, want 1: %+v", st.Index.Counters["adult_filtered"], st.Index.Counters)
	}
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPluginManagementEndpoints(t *testing.T) {
	svc := newTestService(t)
	seedLocal(t, svc)
	writePlugin(t, svc.Config().PluginDir, "testp.lua", testPluginSrc)
	writePlugin(t, svc.Config().PluginDir, "broken.lua", "not lua ???")
	handler := svc.Handler("secret-token")

	do := func(method, path, token string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	decodePlugins := func(rec *httptest.ResponseRecorder) []api.SearchPlugin {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out api.SearchPluginsResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode plugins: %v (%s)", err, rec.Body.String())
		}
		return out.Plugins
	}

	if rec := do(http.MethodGet, "/internal/plugins", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("auth status=%d", rec.Code)
	}
	if rec := do(http.MethodPost, "/internal/plugins", "secret-token", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST list status=%d", rec.Code)
	}
	if rec := do(http.MethodGet, "/internal/plugins/reload", "secret-token", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET reload status=%d", rec.Code)
	}

	plugins := decodePlugins(do(http.MethodGet, "/internal/plugins", "secret-token", nil))
	if len(plugins) != 2 {
		t.Fatalf("plugins=%+v", plugins)
	}
	var testp, broken api.SearchPlugin
	for _, p := range plugins {
		switch p.File {
		case "testp.lua":
			testp = p
		case "broken.lua":
			broken = p
		}
	}
	if !testp.Enabled || testp.ID != "testp" || len(testp.Categories) != 2 {
		t.Fatalf("testp=%+v", testp)
	}
	if broken.Error == "" {
		t.Fatalf("broken error should be reported: %+v", broken)
	}

	// 停用后搜索不再调用该插件。
	body, _ := json.Marshal(api.SearchPluginSetEnabledParams{File: "testp.lua", Enabled: false})
	plugins = decodePlugins(do(http.MethodPost, "/internal/plugins/enable", "secret-token", body))
	for _, p := range plugins {
		if p.File == "testp.lua" && p.Enabled {
			t.Fatalf("testp should be disabled: %+v", p)
		}
	}
	results, err := svc.Search(context.Background(), "ubuntu", 200, 1, 200)
	if err != nil || len(results) != 0 {
		t.Fatalf("disabled plugin should yield no category results: %+v err=%v", results, err)
	}
	// 非法文件名返回 400。
	body, _ = json.Marshal(api.SearchPluginSetEnabledParams{File: "../testp.lua", Enabled: true})
	if rec := do(http.MethodPost, "/internal/plugins/enable", "secret-token", body); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad enable status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/internal/plugins/enable", "secret-token", []byte("{bad")); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json status=%d", rec.Code)
	}

	// 导入 zip 新增插件。
	importZip := makeZip(t, map[string]string{
		"nested/imported.lua": `plugin = { id = "imported", name = "Imported", version = "2.0", categories = {200} }
function search(query, opts)
  return { { info_hash = "ffffffffffffffffffffffffffffffffffffffff", name = "imported result", size = 9, seeders = 3, added = 1, category = opts.category } }
end
`,
	})
	importBody, _ := json.Marshal(api.SearchPluginImportZipParams{Data: importZip})
	rec := do(http.MethodPost, "/internal/plugins/import", "secret-token", importBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
	}
	var importRes api.SearchPluginImportZipResult
	if err := json.Unmarshal(rec.Body.Bytes(), &importRes); err != nil {
		t.Fatalf("decode import: %v", err)
	}
	if len(importRes.Imported) != 1 || importRes.Imported[0] != "imported.lua" || len(importRes.Plugins) != 3 {
		t.Fatalf("import result=%+v", importRes)
	}
	results, err = svc.Search(context.Background(), "ubuntu", 200, 1, 200)
	if err != nil || len(results) != 1 || results[0].Name != "imported result" {
		t.Fatalf("imported plugin search results=%+v err=%v", results, err)
	}
	if rec := do(http.MethodPost, "/internal/plugins/import", "secret-token", []byte(`{"data":"bm90IGEgemlw"}`)); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad import status=%d body=%s", rec.Code, rec.Body.String())
	}

	// reload 仍返回 ok 与完整清单。
	rec = do(http.MethodPost, "/internal/plugins/reload", "secret-token", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("reload status=%d body=%s", rec.Code, rec.Body.String())
	}
	var reload struct {
		OK      bool               `json:"ok"`
		Plugins []api.SearchPlugin `json:"plugins"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reload); err != nil || !reload.OK || len(reload.Plugins) != 3 {
		t.Fatalf("reload body=%s err=%v", rec.Body.String(), err)
	}

	// 删除插件。
	delBody, _ := json.Marshal(api.SearchPluginFileParams{File: "broken.lua"})
	plugins = decodePlugins(do(http.MethodPost, "/internal/plugins/delete", "secret-token", delBody))
	if len(plugins) != 2 {
		t.Fatalf("after delete plugins=%+v", plugins)
	}
	if rec := do(http.MethodPost, "/internal/plugins/delete", "secret-token", delBody); rec.Code != http.StatusBadRequest {
		t.Fatalf("delete missing status=%d", rec.Code)
	}
}

func makeEngineTorrent(t *testing.T, name string, length int64) ([]byte, string) {
	t.Helper()
	infoBytes, err := bencode.Marshal(metainfo.Info{
		Name:        name,
		Length:      length,
		PieceLength: length,
		Pieces:      make([]byte, 20),
	})
	if err != nil {
		t.Fatal(err)
	}
	mi := &metainfo.MetaInfo{InfoBytes: infoBytes}
	data, err := bencode.Marshal(mi)
	if err != nil {
		t.Fatal(err)
	}
	return data, strings.ToLower(mi.HashInfoBytes().HexString())
}

func startFakeEngineForServer(t *testing.T, name string, created time.Time) (*httptest.Server, []byte, string) {
	t.Helper()
	data, hash := makeEngineTorrent(t, name, 4)
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer engine-token" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		switch r.URL.Path {
		case "/letgo.v1.DownloadService/list":
			writeJSON(w, http.StatusOK, api.ListResult{Tasks: []*api.Task{
				{ID: "bt-engine-1", URL: "magnet:?xt=urn:btih:" + hash, Protocol: "BT", CreatedAt: created},
				{ID: "http-1", URL: "https://example.test/file.zip", Protocol: "HTTP", CreatedAt: created},
			}})
		case "/letgo.v1.DownloadService/export_torrent":
			writeJSON(w, http.StatusOK, api.ExportTorrentResult{Data: data})
		default:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		}
	}))
	t.Cleanup(srv.Close)
	return srv, data, hash
}

func writeEngineInfo(t *testing.T, dir string, srv *httptest.Server) {
	t.Helper()
	if err := engineinfo.Write(dir, engineinfo.Info{
		Version:   engineinfo.Version,
		Addr:      "tcp:" + strings.TrimPrefix(srv.URL, "http://"),
		Token:     "engine-token",
		Transport: "http",
		PID:       1,
		ConfigDir: dir,
	}); err != nil {
		t.Fatalf("engineinfo.Write: %v", err)
	}
}

func TestEngineMetadataSyncImportsBTTasksBypassingFilters(t *testing.T) {
	svc := newTestService(t)
	svc.SetFilter(true, true)
	created := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	srv, _, hash := startFakeEngineForServer(t, "game game game game crack pack", created)
	writeEngineInfo(t, svc.Config().ConfigDir, srv)

	res, err := svc.SyncEngine(context.Background())
	if err != nil {
		t.Fatalf("SyncEngine: %v", err)
	}
	if res.Tasks != 1 || res.Exported != 1 || res.Skipped != 0 || len(res.Items) != 1 {
		t.Fatalf("sync result mismatch: %+v", res)
	}

	results, err := svc.Search(context.Background(), "crack", 0, 1, 200)
	if err != nil || len(results) != 1 {
		t.Fatalf("Search engine-synced torrent: results=%+v err=%v", results, err)
	}
	got := results[0]
	if got.InfoHash != strings.ToUpper(hash) || got.Name != "game game game game crack pack" ||
		got.Size != 4 || got.NumFiles != 1 || got.Added != created.Unix() || got.Source != "dht" {
		t.Fatalf("engine-synced search result mismatch: %+v", got)
	}

	stats := svc.Stats(context.Background())
	if stats.Index.Count != 1 || stats.Index.Counters["engine_synced"] != 1 {
		t.Fatalf("index stats mismatch: %+v", stats.Index)
	}
	if stats.EngineSync == nil || !stats.EngineSync.Enabled || stats.EngineSync.Tasks != 1 ||
		stats.EngineSync.Runs != 1 || stats.EngineSync.Exported != 1 || stats.EngineSync.Errors != 0 {
		t.Fatalf("engine sync stats mismatch: %+v", stats.EngineSync)
	}

	// 第二次同步命中任务缓存，不重复写入索引。
	res, err = svc.SyncEngine(context.Background())
	if err != nil {
		t.Fatalf("second SyncEngine: %v", err)
	}
	if res.Tasks != 1 || res.Exported != 0 || len(res.Items) != 0 {
		t.Fatalf("second sync result mismatch: %+v", res)
	}
	stats = svc.Stats(context.Background())
	if stats.Index.Counters["engine_synced"] != 1 || stats.EngineSync.Runs != 2 {
		t.Fatalf("repeat sync stats mismatch: %+v %+v", stats.Index, stats.EngineSync)
	}
}

func TestStartRunsEngineMetadataSyncLoop(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(dir)
	cfg.CrawlerEnabled = false
	cfg.FeedsEnabled = false
	cfg.EngineSyncInterval = 30 * time.Millisecond
	cfg.Trackers = []string{"udp://tracker.example:1337/announce"}
	created := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	srv, _, hash := startFakeEngineForServer(t, "loop-sync.bin", created)
	writeEngineInfo(t, dir, srv)

	svc, err := New(cfg, quietLogger())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { svc.Close() })
	if err := svc.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if n, err := svc.Store().Count(context.Background()); err == nil && n == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	results, err := svc.Search(context.Background(), "loop-sync", 0, 1, 200)
	if err != nil || len(results) != 1 || results[0].InfoHash != strings.ToUpper(hash) {
		t.Fatalf("loop sync search: results=%+v err=%v", results, err)
	}
	if stats := svc.Stats(context.Background()); stats.EngineSync == nil || stats.EngineSync.Runs < 1 || stats.EngineSync.Exported != 1 {
		t.Fatalf("loop sync stats mismatch: %+v", stats.EngineSync)
	}
}
