// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func quietLogger() *log.Logger { return log.New(io.Discard, "", 0) }

func writePlugin(t *testing.T, dir, name, src string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEnsureBuiltinOnlyCreatesWhenMissing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "plugins")
	if err := EnsureBuiltin(dir); err != nil {
		t.Fatalf("EnsureBuiltin: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "apibay.lua"))
	if err != nil {
		t.Fatalf("apibay.lua not written: %v", err)
	}
	if string(data) != string(BuiltinApibay()) || !strings.Contains(string(data), "function search") {
		t.Fatalf("unexpected builtin content: %q", data)
	}
	// 已存在目录时不覆盖也不新增。
	custom := filepath.Join(t.TempDir(), "existing")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBuiltin(custom); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(custom, "apibay.lua")); !os.IsNotExist(err) {
		t.Fatalf("existing dir should not be touched: %v", err)
	}
}

func TestSearchAllValidationAndMetadata(t *testing.T) {
	dir := t.TempDir()
	writePlugin(t, dir, "demo.lua", `
plugin = { id = "demo", name = "Demo Site", version = "1.0.0", description = "d", categories = {0, 200} }
function search(query, opts)
  return {
    { info_hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", name = "  Demo Result  ", size = "2048", seeders = 10, leechers = "3", added = 100, category = opts.category, num_files = 2, status = "ok" },
    { info_hash = "0000000000000000000000000000000000000000", name = "zero" },
    { info_hash = "not-a-hash", name = "bad" },
    { info_hash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" },
  }
end
`)
	m := NewManager(Config{Dir: dir, MaxResults: 200, Logger: quietLogger()})
	outcomes := m.SearchAll(context.Background(), "ubuntu", 200, 1)
	if len(outcomes) != 1 || outcomes[0].Err != nil {
		t.Fatalf("outcomes=%+v", outcomes)
	}
	oc := outcomes[0]
	if oc.ID != "demo" || oc.Source != "Demo Site" {
		t.Fatalf("meta mismatch: %+v", oc)
	}
	if len(oc.Items) != 2 {
		t.Fatalf("want 2 valid items, got %+v", oc.Items)
	}
	it := oc.Items[0]
	if it.InfoHash != "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" || it.Name != "Demo Result" ||
		it.Size != 2048 || it.Seeders != 10 || it.Leechers != 3 || it.Added != 100 ||
		it.Category != 200 || it.NumFiles != 2 || it.Status != "ok" {
		t.Fatalf("item mismatch: %+v", it)
	}
	if oc.Items[1].Name != "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB" {
		t.Fatalf("name fallback mismatch: %+v", oc.Items[1])
	}
	metas := m.List()
	if len(metas) != 1 || metas[0].ID != "demo" || len(metas[0].Categories) != 2 {
		t.Fatalf("List=%+v", metas)
	}
}

func TestSearchAllLimitsPluginResults(t *testing.T) {
	dir := t.TempDir()
	writePlugin(t, dir, "many.lua", `
plugin = { id = "many", name = "Many" }
function search(query, opts)
  local out = {}
  for i = 1, 50 do
    local h = string.format("%040x", i)
    table.insert(out, { info_hash = h, name = "n" .. i, seeders = i })
  end
  return out
end
`)
	m := NewManager(Config{Dir: dir, MaxResults: 5, Logger: quietLogger()})
	outcomes := m.SearchAll(context.Background(), "x", 0, 1)
	if len(outcomes) != 1 || len(outcomes[0].Items) != 5 {
		t.Fatalf("expected capped 5 items, got %+v", outcomes)
	}
}

func TestHTTPJSONURLLogAPIs(t *testing.T) {
	var gotQuery, gotCat, gotPage, gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		gotCat = r.URL.Query().Get("cat")
		gotPage = r.URL.Query().Get("page")
		gotHeader = r.Header.Get("X-Test")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"hash":"cccccccccccccccccccccccccccccccccccccccc","name":"来自 HTTP","seeders":7}`)
	}))
	defer srv.Close()

	dir := t.TempDir()
	src := `
plugin = { id = "httpdemo", name = "HTTP Demo" }
function search(query, opts)
  log.info("searching", query)
  local u = "` + srv.URL + `/q?q=" .. url.escape(query) .. "&cat=" .. tostring(opts.category) .. "&page=" .. tostring(opts.page)
  local resp, err = http.get(u, { headers = { ["X-Test"] = "yes" }, timeout = 5 })
  if err then return nil, err end
  if resp.status ~= 200 then return nil, "HTTP " .. tostring(resp.status) end
  local data, derr = json.decode(resp.body)
  if not data then return nil, derr end
  local encoded = json.encode({ ok = true })
  if not encoded then return nil, "json.encode failed" end
  return { { info_hash = data.hash, name = data.name, seeders = data.seeders, size = 1, added = 1 } }
end
`
	writePlugin(t, dir, "http.lua", src)
	m := NewManager(Config{Dir: dir, Logger: quietLogger()})
	outcomes := m.SearchAll(context.Background(), "ubuntu 桌面", 200, 2)
	if len(outcomes) != 1 || outcomes[0].Err != nil {
		t.Fatalf("outcomes=%+v", outcomes)
	}
	if gotQuery != "ubuntu 桌面" || gotCat != "200" || gotPage != "2" || gotHeader != "yes" {
		t.Fatalf("request mismatch query=%q cat=%q page=%q header=%q", gotQuery, gotCat, gotPage, gotHeader)
	}
	if len(outcomes[0].Items) != 1 || outcomes[0].Items[0].Name != "来自 HTTP" || outcomes[0].Items[0].Seeders != 7 {
		t.Fatalf("items=%+v", outcomes[0].Items)
	}
}

func TestErrorTimeoutAndIsolation(t *testing.T) {
	dir := t.TempDir()
	writePlugin(t, dir, "a_good.lua", `
plugin = { id = "good", name = "Good" }
function search(query, opts)
  return { { info_hash = "dddddddddddddddddddddddddddddddddddddddd", name = "good", seeders = 1 } }
end
`)
	writePlugin(t, dir, "b_error.lua", `
plugin = { id = "bad", name = "Bad" }
function search(query, opts)
  error("boom")
end
`)
	writePlugin(t, dir, "c_syntax.lua", `this is not lua ???`)
	writePlugin(t, dir, "d_slow.lua", `
plugin = { id = "slow", name = "Slow" }
function search(query, opts)
  while true do end
end
`)
	m := NewManager(Config{Dir: dir, Timeout: 150 * time.Millisecond, Logger: quietLogger()})
	start := time.Now()
	outcomes := m.SearchAll(context.Background(), "x", 0, 1)
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Fatalf("SearchAll took too long: %s", elapsed)
	}
	byID := map[string]Outcome{}
	for _, oc := range outcomes {
		byID[oc.ID] = oc
	}
	good, ok := byID["good"]
	if !ok || good.Err != nil || len(good.Items) != 1 {
		t.Fatalf("good outcome=%+v", good)
	}
	if oc, ok := byID["bad"]; !ok || oc.Err == nil {
		t.Fatalf("bad outcome should carry error: %+v", oc)
	}
	if oc, ok := byID["slow"]; !ok || oc.Err == nil {
		t.Fatalf("slow outcome should time out: %+v", oc)
	}
	if st := m.Stats(); st.Errors < 3 || st.Timeouts < 1 {
		t.Fatalf("stats=%+v", st)
	}
}

func TestSandboxHidesDangerousGlobals(t *testing.T) {
	dir := t.TempDir()
	writePlugin(t, dir, "sandbox.lua", `
plugin = { id = "sandbox", name = "Sandbox" }
function search(query, opts)
  if io ~= nil or os ~= nil or debug ~= nil or package ~= nil or dofile ~= nil or loadfile ~= nil or require ~= nil then
    return nil, "dangerous global exposed"
  end
  return {}
end
`)
	m := NewManager(Config{Dir: dir, Logger: quietLogger()})
	outcomes := m.SearchAll(context.Background(), "x", 0, 1)
	if len(outcomes) != 1 || outcomes[0].Err != nil {
		t.Fatalf("sandbox check failed: %+v", outcomes)
	}
}

func TestReloadAndAutoDetectChanges(t *testing.T) {
	dir := t.TempDir()
	path := writePlugin(t, dir, "p.lua", `
plugin = { id = "p", name = "P" }
function search(query, opts)
  return { { info_hash = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee", name = "v1", seeders = 1 } }
end
`)
	m := NewManager(Config{Dir: dir, Logger: quietLogger()})
	searchName := func() string {
		oc := m.SearchAll(context.Background(), "x", 0, 1)
		if len(oc) != 1 || oc[0].Err != nil || len(oc[0].Items) != 1 {
			t.Fatalf("search outcome=%+v", oc)
		}
		return oc[0].Items[0].Name
	}
	if got := searchName(); got != "v1" {
		t.Fatalf("name=%q", got)
	}
	// 修改文件大小并更新时间，自动检测重新编译。
	if err := os.WriteFile(path, []byte(`
plugin = { id = "p", name = "P" }
function search(query, opts)
  return { { info_hash = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee", name = "v2-longer-content", seeders = 1 } }
end
`), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Second)
	_ = os.Chtimes(path, future, future)
	if got := searchName(); got != "v2-longer-content" {
		t.Fatalf("auto reload failed: name=%q", got)
	}
	// 显式 Reload 后仍可用。
	m.Reload()
	if got := searchName(); got != "v2-longer-content" {
		t.Fatalf("after Reload name=%q", got)
	}
}

func TestBuiltinApibayLoads(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "plugins")
	if err := EnsureBuiltin(dir); err != nil {
		t.Fatal(err)
	}
	m := NewManager(Config{Dir: dir, Logger: quietLogger()})
	metas := m.List()
	if len(metas) != 1 || metas[0].ID != "apibay" || metas[0].Name != "apibay.org" || len(metas[0].Categories) != 6 {
		t.Fatalf("builtin plugin meta=%+v", metas)
	}
}

func makePluginZip(t *testing.T, files map[string]string) []byte {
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

func TestManagementCatalogToggleAndDelete(t *testing.T) {
	dir := t.TempDir()
	writePlugin(t, dir, "good.lua", `
plugin = { id = "good", name = "Good", version = "1.0", description = "desc", categories = {0, 200} }
function search(query, opts)
  return { { info_hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", name = "good", seeders = 1 } }
end
`)
	writePlugin(t, dir, "broken.lua", `this is not lua ???`)
	m := NewManager(Config{Dir: dir, Logger: quietLogger()})

	catalog := m.Catalog()
	if len(catalog) != 2 {
		t.Fatalf("catalog=%+v", catalog)
	}
	byFile := map[string]Info{}
	for _, info := range catalog {
		byFile[info.File] = info
	}
	good := byFile["good.lua"]
	if !good.Enabled || good.Error != "" || good.ID != "good" || good.Name != "Good" ||
		good.Version != "1.0" || good.Description != "desc" || len(good.Categories) != 2 {
		t.Fatalf("good catalog=%+v", good)
	}
	if broken := byFile["broken.lua"]; !broken.Enabled || broken.Error == "" || broken.ID != "broken" {
		t.Fatalf("broken catalog=%+v", broken)
	}
	if got := m.List(); len(got) != 1 || got[0].ID != "good" {
		t.Fatalf("List=%+v", got)
	}

	if err := m.SetEnabled("good.lua", false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "good.lua.disabled")); err != nil {
		t.Fatalf("disabled file missing: %v", err)
	}
	if err := m.SetEnabled("good.lua", false); err != nil {
		t.Fatalf("idempotent disable: %v", err)
	}
	for _, oc := range m.SearchAll(context.Background(), "x", 0, 1) {
		if oc.ID == "good" {
			t.Fatalf("disabled plugin must not run: %+v", oc)
		}
	}
	catalog = m.Catalog()
	for _, info := range catalog {
		if info.File == "good.lua" && info.Enabled {
			t.Fatalf("good should be disabled: %+v", info)
		}
	}
	if st := m.Stats(); st.Loaded != 0 {
		t.Fatalf("loaded stats should be 0: %+v", st)
	}

	if err := m.SetEnabled("good.lua", true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	foundGood := false
	for _, oc := range m.SearchAll(context.Background(), "x", 0, 1) {
		if oc.ID == "good" && oc.Err == nil && len(oc.Items) == 1 {
			foundGood = true
		}
	}
	if !foundGood {
		t.Fatalf("re-enabled search outcomes=%+v", m.SearchAll(context.Background(), "x", 0, 1))
	}
	if err := m.Delete("broken.lua"); err != nil {
		t.Fatalf("delete broken: %v", err)
	}
	if err := m.Delete("broken.lua"); err == nil {
		t.Fatal("deleting missing plugin should fail")
	}
	if len(m.Catalog()) != 1 {
		t.Fatalf("catalog after delete=%+v", m.Catalog())
	}
	for _, bad := range []string{"", "../good.lua", "sub/good.lua", "good.txt", ".hidden.lua", "good.lua.disabled", "bad:name.lua"} {
		if err := m.SetEnabled(bad, false); err == nil {
			t.Fatalf("SetEnabled should reject %q", bad)
		}
		if err := m.Delete(bad); err == nil {
			t.Fatalf("Delete should reject %q", bad)
		}
	}
}

func TestImportZipInstallReplaceAndValidation(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(Config{Dir: dir, Logger: quietLogger()})
	pluginSrc := func(id, name string) string {
		return `
plugin = { id = "` + id + `", name = "` + name + `", version = "1.0", categories = {0} }
function search(query, opts)
  return { { info_hash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", name = "` + name + `", seeders = 1 } }
end
`
	}
	zipData := makePluginZip(t, map[string]string{
		"wrap/first.lua":  pluginSrc("first", "First"),
		"second.lua":      pluginSrc("second", "Second"),
		"docs/readme.txt": "ignored",
		"nested/again.md": "ignored",
	})
	imported, err := m.ImportZip(zipData)
	if err != nil {
		t.Fatalf("ImportZip: %v", err)
	}
	if strings.Join(imported, ",") != "first.lua,second.lua" {
		t.Fatalf("imported=%v", imported)
	}
	outcomes := m.SearchAll(context.Background(), "x", 0, 1)
	if len(outcomes) != 2 {
		t.Fatalf("outcomes=%+v", outcomes)
	}
	catalog := m.Catalog()
	if len(catalog) != 2 || catalog[0].File != "first.lua" || catalog[0].ID != "first" ||
		!catalog[0].Enabled || catalog[1].File != "second.lua" {
		t.Fatalf("catalog=%+v", catalog)
	}

	// 停用后重新导入同名插件应覆盖并重新启用。
	if err := m.SetEnabled("second.lua", false); err != nil {
		t.Fatal(err)
	}
	updated := makePluginZip(t, map[string]string{"second.lua": pluginSrc("second", "Second Updated")})
	if imported, err = m.ImportZip(updated); err != nil || len(imported) != 1 || imported[0] != "second.lua" {
		t.Fatalf("reimport imported=%v err=%v", imported, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "second.lua.disabled")); !os.IsNotExist(err) {
		t.Fatalf("disabled counterpart should be removed: %v", err)
	}
	for _, info := range m.Catalog() {
		if info.File == "second.lua" && (!info.Enabled || info.Name != "Second Updated") {
			t.Fatalf("updated catalog=%+v", info)
		}
	}

	if _, err := m.ImportZip(nil); err == nil {
		t.Fatal("empty zip should fail")
	}
	if _, err := m.ImportZip([]byte("not a zip")); err == nil {
		t.Fatal("invalid zip should fail")
	}
	if _, err := m.ImportZip(makePluginZip(t, map[string]string{"readme.txt": "no lua"})); err == nil {
		t.Fatal("zip without lua should fail")
	}
	if _, err := m.ImportZip(makePluginZip(t, map[string]string{"bad.lua": "not lua ???"})); err == nil {
		t.Fatal("zip with invalid lua should fail")
	}
	if _, err := m.ImportZip(makePluginZip(t, map[string]string{
		"a/dup.lua": pluginSrc("a", "A"),
		"b/dup.lua": pluginSrc("b", "B"),
	})); err == nil {
		t.Fatal("duplicate basename should fail")
	}
	// 单个 lua 条目超过 1 MiB 限制（高度可压缩内容仍按解压后大小判断）。
	big := makePluginZip(t, map[string]string{"big.lua": strings.Repeat(" ", maxPluginLuaBytes+1)})
	if _, err := m.ImportZip(big); err == nil {
		t.Fatal("oversized lua entry should fail")
	}
	// 符号链接条目拒绝。
	var symBuf bytes.Buffer
	zw := zip.NewWriter(&symBuf)
	h := &zip.FileHeader{Name: "link.lua", Method: zip.Store}
	h.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(w, "target")
	_ = zw.Close()
	if _, err := m.ImportZip(symBuf.Bytes()); err == nil {
		t.Fatal("symlink entry should fail")
	}
	// 失败导入不能留下半成品或临时文件。
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".plugin-import-") {
			t.Fatalf("temp file leaked: %s", e.Name())
		}
	}
}
