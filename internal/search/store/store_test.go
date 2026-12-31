// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "search.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestUpsertSearchAliasAndFiles(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()

	tor := Torrent{
		InfoHash:  "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Name:      "Romaji Title",
		TotalSize: 1234,
		FileCount: 2,
		Files:     []File{{Path: "a.mkv", Size: 1000}, {Path: "b.srt", Size: 234}},
		CreatedAt: 100,
	}
	if err := st.Upsert(tor); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	// 相同 infohash 再插入应被忽略。
	if err := st.Upsert(Torrent{InfoHash: tor.InfoHash, Name: "Duplicate", CreatedAt: 999}); err != nil {
		t.Fatalf("Upsert duplicate: %v", err)
	}
	if err := st.Upsert(Torrent{
		InfoHash:  "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Name:      "中文名称 1080p",
		TotalSize: 2048,
		FileCount: 1,
		Files:     []File{{Path: "movie.mkv", Size: 2048}},
		CreatedAt: 200,
	}); err != nil {
		t.Fatalf("Upsert second: %v", err)
	}

	// 未设置 alias 时展示 name。
	items, total, err := st.Search(ctx, "Romaji", 1, 10)
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("Search name: items=%+v total=%d err=%v", items, total, err)
	}
	if items[0].Name != "Romaji Title" || len(items[0].Files) != 2 || items[0].Files[1].Path != "b.srt" {
		t.Fatalf("unexpected item: %+v", items[0])
	}

	// SetAlias 对存在的记录返回 true，不存在的返回 false。
	if ok, err := st.SetAlias(tor.InfoHash, "地狱占星师 合集"); err != nil || !ok {
		t.Fatalf("SetAlias existing: ok=%v err=%v", ok, err)
	}
	if ok, err := st.SetAlias("cccccccccccccccccccccccccccccccccccccccc", "x"); err != nil || ok {
		t.Fatalf("SetAlias missing: ok=%v err=%v", ok, err)
	}

	// 搜索 alias 能命中，且展示名优先使用 alias。
	items, total, err = st.Search(ctx, "地狱占星师", 1, 10)
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("Search alias: items=%+v total=%d err=%v", items, total, err)
	}
	if items[0].Name != "地狱占星师 合集" || items[0].Alias != "地狱占星师 合集" {
		t.Fatalf("display name should prefer alias: %+v", items[0])
	}

	// 多关键词 AND。
	_, total, _ = st.Search(ctx, "地狱 占星师", 1, 10)
	if total != 1 {
		t.Fatalf("multi keyword total=%d, want 1", total)
	}
	_, total, _ = st.Search(ctx, "地狱 不存在", 1, 10)
	if total != 0 {
		t.Fatalf("AND mismatch total=%d, want 0", total)
	}

	// 空查询按 created_at 倒序。
	items, total, err = st.Search(ctx, "", 1, 10)
	if err != nil || total != 2 || len(items) != 2 {
		t.Fatalf("Search all: items=%+v total=%d err=%v", items, total, err)
	}
	if items[0].InfoHash != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" || items[1].InfoHash != tor.InfoHash {
		t.Fatalf("order mismatch: %+v", items)
	}

	// 分页。
	items, _, err = st.Search(ctx, "", 2, 1)
	if err != nil || len(items) != 1 || items[0].InfoHash != tor.InfoHash {
		t.Fatalf("page 2 mismatch: %+v err=%v", items, err)
	}

	// 特殊 LIKE 字符按字面匹配。
	if err := st.Upsert(Torrent{InfoHash: strings.Repeat("d", 40), Name: "100%_done", CreatedAt: 300}); err != nil {
		t.Fatal(err)
	}
	_, total, _ = st.Search(ctx, "%", 1, 10)
	if total != 1 {
		t.Fatalf("escaped %% total=%d, want 1", total)
	}
	_, total, _ = st.Search(ctx, "_", 1, 10)
	if total != 1 {
		t.Fatalf("escaped _ total=%d, want 1", total)
	}

	// Count / Stats / IncrStat。
	if n, err := st.Count(ctx); err != nil || n != 3 {
		t.Fatalf("Count=%d err=%v", n, err)
	}
	if err := st.IncrStat("fetched", 1); err != nil {
		t.Fatal(err)
	}
	if err := st.IncrStat("fetched", 2); err != nil {
		t.Fatal(err)
	}
	stats, err := st.Stats(ctx)
	if err != nil || stats["fetched"] != 3 {
		t.Fatalf("Stats=%v err=%v", stats, err)
	}
}

func TestLatest(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	for i, h := range []string{
		"1111111111111111111111111111111111111111",
		"2222222222222222222222222222222222222222",
		"3333333333333333333333333333333333333333",
	} {
		if err := st.Upsert(Torrent{InfoHash: h, Name: h, CreatedAt: int64(i + 1)}); err != nil {
			t.Fatal(err)
		}
	}
	items, err := st.Latest(ctx, 1, 2)
	if err != nil || len(items) != 2 {
		t.Fatalf("Latest: %+v err=%v", items, err)
	}
	if items[0].InfoHash != "3333333333333333333333333333333333333333" {
		t.Fatalf("Latest order wrong: %+v", items)
	}
}

func TestUpsertEnginePreservesAliasAndCreatedAt(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := st.Upsert(Torrent{
		InfoHash:  hash,
		Name:      "Old RSS Name",
		TotalSize: 1,
		FileCount: 1,
		CreatedAt: 100,
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if ok, err := st.SetAlias(hash, "RSS Alias"); err != nil || !ok {
		t.Fatalf("SetAlias ok=%v err=%v", ok, err)
	}
	if err := st.UpsertEngine(Torrent{
		InfoHash:  hash,
		Name:      "Engine Name",
		TotalSize: 4096,
		FileCount: 2,
		Files:     []File{{Path: "a.mkv", Size: 4096}, {Path: "b.srt", Size: 128}},
		CreatedAt: 999,
	}); err != nil {
		t.Fatalf("UpsertEngine update: %v", err)
	}
	items, total, err := st.Search(ctx, "Engine Name", 1, 10)
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("Search updated name: items=%+v total=%d err=%v", items, total, err)
	}
	got := items[0]
	if got.Alias != "RSS Alias" || got.Name != "RSS Alias" || got.CreatedAt != 100 ||
		got.TotalSize != 4096 || got.FileCount != 2 || len(got.Files) != 2 {
		t.Fatalf("engine update should preserve alias/created_at and update metadata: %+v", got)
	}

	newHash := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := st.UpsertEngine(Torrent{
		InfoHash:  newHash,
		Name:      "Fresh Engine Torrent",
		TotalSize: 2048,
		FileCount: 1,
		Files:     []File{{Path: "fresh.bin", Size: 2048}},
		CreatedAt: 555,
	}); err != nil {
		t.Fatalf("UpsertEngine insert: %v", err)
	}
	items, total, err = st.Search(ctx, "Fresh Engine", 1, 10)
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("Search fresh: items=%+v total=%d err=%v", items, total, err)
	}
	if items[0].InfoHash != newHash || items[0].CreatedAt != 555 || items[0].Alias != "" {
		t.Fatalf("fresh engine record mismatch: %+v", items[0])
	}
}
