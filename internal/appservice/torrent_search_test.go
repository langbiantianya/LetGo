// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package appservice

import (
	"context"
	"errors"
	"strings"
	"testing"

	"letgo/internal/api"
	"letgo/internal/store"
)

type fakeTorrentSearcher struct {
	called   bool
	gotQuery string
	gotCat   int
	items    []api.TorrentSearchItem
	err      error
}

func (f *fakeTorrentSearcher) Search(_ context.Context, query string, category int) ([]api.TorrentSearchItem, error) {
	f.called = true
	f.gotQuery = query
	f.gotCat = category
	return f.items, f.err
}

func TestSearchTorrentsRequiresLabSwitch(t *testing.T) {
	s := New(nil, nil)
	s.SetSettings(store.Settings{TorrentSearch: false})
	fake := &fakeTorrentSearcher{}
	s.SetTorrentSearcher(fake)

	err := s.Call(context.Background(), api.MethodSearchTorrents,
		&api.SearchTorrentsParams{Query: "ubuntu", Category: 200}, &api.SearchTorrentsResult{})
	if err == nil || !strings.Contains(err.Error(), "实验室") {
		t.Fatalf("expected lab switch error, got %v", err)
	}
	if fake.called {
		t.Fatal("searcher must not be called when switch is off")
	}
}

func TestSearchTorrentsDispatchAndEmptySlice(t *testing.T) {
	s := New(nil, nil)
	s.SetSettings(store.Settings{TorrentSearch: true})
	fake := &fakeTorrentSearcher{}
	s.SetTorrentSearcher(fake)

	out := &api.SearchTorrentsResult{}
	if err := s.Call(context.Background(), api.MethodSearchTorrents,
		&api.SearchTorrentsParams{Query: "debian", Category: 100}, out); err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if !fake.called || fake.gotQuery != "debian" || fake.gotCat != 100 {
		t.Fatalf("searcher args mismatch: %+v", fake)
	}
	if out.Results == nil || len(out.Results) != 0 {
		t.Fatalf("nil results should be normalized to empty slice: %+v", out.Results)
	}

	fake.items = []api.TorrentSearchItem{{InfoHash: "ABCDEF", Name: "item", Magnet: "magnet:?xt=urn:btih:ABCDEF"}}
	if err := s.Call(context.Background(), api.MethodSearchTorrents,
		&api.SearchTorrentsParams{Query: "debian"}, out); err != nil {
		t.Fatalf("second search failed: %v", err)
	}
	if len(out.Results) != 1 || out.Results[0].Name != "item" {
		t.Fatalf("unexpected results: %+v", out.Results)
	}

	fake.err = errors.New("upstream down")
	if err := s.Call(context.Background(), api.MethodSearchTorrents,
		&api.SearchTorrentsParams{Query: "debian"}, out); err == nil || !strings.Contains(err.Error(), "upstream down") {
		t.Fatalf("expected upstream error passthrough, got %v", err)
	}
}

type fakeSearchPluginManager struct {
	list     []api.SearchPlugin
	err      error
	gotFile  string
	gotOn    bool
	gotData  []byte
	reloaded bool
}

func (f *fakeSearchPluginManager) ListPlugins(context.Context) ([]api.SearchPlugin, error) {
	return f.list, f.err
}

func (f *fakeSearchPluginManager) ReloadPlugins(context.Context) ([]api.SearchPlugin, error) {
	f.reloaded = true
	return f.list, f.err
}

func (f *fakeSearchPluginManager) SetPluginEnabled(_ context.Context, file string, enabled bool) ([]api.SearchPlugin, error) {
	f.gotFile, f.gotOn = file, enabled
	return f.list, f.err
}

func (f *fakeSearchPluginManager) DeletePlugin(_ context.Context, file string) ([]api.SearchPlugin, error) {
	f.gotFile = file
	return f.list, f.err
}

func (f *fakeSearchPluginManager) ImportPluginZip(_ context.Context, data []byte) (api.SearchPluginImportZipResult, error) {
	f.gotData = append([]byte(nil), data...)
	return api.SearchPluginImportZipResult{Imported: []string{"demo.lua"}, Plugins: f.list}, f.err
}

func TestSearchPluginsRequireSwitchAndManager(t *testing.T) {
	s := New(nil, nil)
	s.SetSettings(store.Settings{TorrentSearch: false})
	out := &api.SearchPluginsResult{}
	err := s.Call(context.Background(), api.MethodSearchPluginsList, &api.Empty{}, out)
	if err == nil || !strings.Contains(err.Error(), "实验室") {
		t.Fatalf("switch off error=%v", err)
	}

	s.SetSettings(store.Settings{TorrentSearch: true})
	err = s.Call(context.Background(), api.MethodSearchPluginsList, &api.Empty{}, out)
	if err == nil || !strings.Contains(err.Error(), "未配置") {
		t.Fatalf("nil manager error=%v", err)
	}
}

func TestSearchPluginsDispatch(t *testing.T) {
	s := New(nil, nil)
	s.SetSettings(store.Settings{TorrentSearch: true})
	fake := &fakeSearchPluginManager{list: []api.SearchPlugin{{File: "demo.lua", ID: "demo", Enabled: true}}}
	s.SetSearchPluginManager(fake)

	out := &api.SearchPluginsResult{}
	if err := s.Call(context.Background(), api.MethodSearchPluginsList, &api.Empty{}, out); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(out.Plugins) != 1 || out.Plugins[0].Categories == nil || len(out.Plugins[0].Categories) != 0 {
		t.Fatalf("list out=%+v", out.Plugins)
	}
	if err := s.Call(context.Background(), api.MethodSearchPluginsReload, &api.Empty{}, out); err != nil || !fake.reloaded {
		t.Fatalf("reload err=%v reloaded=%v", err, fake.reloaded)
	}
	if err := s.Call(context.Background(), api.MethodSearchPluginSetEnabled,
		&api.SearchPluginSetEnabledParams{File: "demo.lua", Enabled: false}, out); err != nil {
		t.Fatalf("set enabled: %v", err)
	}
	if fake.gotFile != "demo.lua" || fake.gotOn {
		t.Fatalf("set args file=%q on=%v", fake.gotFile, fake.gotOn)
	}
	if err := s.Call(context.Background(), api.MethodSearchPluginDelete,
		&api.SearchPluginFileParams{File: "demo.lua"}, out); err != nil || fake.gotFile != "demo.lua" {
		t.Fatalf("delete err=%v file=%q", err, fake.gotFile)
	}
	importOut := &api.SearchPluginImportZipResult{}
	if err := s.Call(context.Background(), api.MethodSearchPluginImportZip,
		&api.SearchPluginImportZipParams{Data: []byte("zipdata")}, importOut); err != nil {
		t.Fatalf("import: %v", err)
	}
	if string(fake.gotData) != "zipdata" || len(importOut.Imported) != 1 || len(importOut.Plugins) != 1 {
		t.Fatalf("import out=%+v gotData=%q", importOut, fake.gotData)
	}
	// 参数/结果类型错误必须显式报错。
	if err := s.Call(context.Background(), api.MethodSearchPluginsList, &api.SearchTorrentsParams{}, out); err == nil {
		t.Fatal("wrong input type should fail")
	}
	if err := s.Call(context.Background(), api.MethodSearchPluginDelete,
		&api.SearchPluginFileParams{File: "x"}, &api.Empty{}); err == nil {
		t.Fatal("wrong output type should fail")
	}
}
