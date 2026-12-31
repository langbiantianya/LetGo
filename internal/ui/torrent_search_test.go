// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/locales"
)

type stubSearchClient struct {
	nopClient
	mu    sync.Mutex
	items []api.TorrentSearchItem
	err   error
	calls []api.SearchTorrentsParams
}

func (c *stubSearchClient) SearchTorrents(p api.SearchTorrentsParams) ([]api.TorrentSearchItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, p)
	return c.items, c.err
}

func TestTorrentSearchToolbarSwitchAndPage(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	defer themeTestReset(t)

	svc := &stubSearchClient{
		items: []api.TorrentSearchItem{{
			InfoHash: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
			Name:     "ubuntu-24.04-desktop-amd64.iso",
			Magnet:   "magnet:?xt=urn:btih:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
			Size:     5 << 30,
			Seeders:  1234,
			Leechers: 56,
			Added:    1700000000,
			Status:   "vip",
		}},
	}
	m := newShellOnlyMainWindow(t)
	GlobalSettings.TorrentSearch = false
	m.torrentSearchPage = ui.NewSignal(false)
	m.torrentSearchOn = ui.NewSignal(false)
	m.torrentSearchRevision = ui.NewSignal(uint64(0))
	m.ts = newTorrentSearchState(svc, m.post)

	tt := ui.NewTester(func() { m.view() }, 1200, 700)
	tt.Frame()
	if _, ok := tt.Find(locales.MainToolbarTorrentSearch()); ok {
		t.Fatal("search icon must be hidden when lab switch is off")
	}

	// 开关打开后工具栏出现搜索图标，点击切到整窗搜索页。
	GlobalSettings.TorrentSearch = true
	m.syncTorrentSearchFlag()
	tt.Frame()
	if _, ok := tt.Find(locales.MainToolbarTorrentSearch()); !ok {
		t.Fatalf("search icon missing when lab switch on: %v", tt.Texts())
	}
	if err := tt.Click(locales.MainToolbarTorrentSearch()); err != nil {
		t.Fatalf("click search icon: %v", err)
	}
	tt.Frame()
	if !m.torrentSearchPage.Peek() {
		t.Fatal("clicking search icon should open torrent search page")
	}
	if !tt.HasText(locales.TorrentSearchSourceHint()) {
		t.Fatalf("search page missing source hint: %v", tt.Texts())
	}
	if _, ok := tt.Find(locales.MainToolbarNew()); ok {
		t.Fatal("main toolbar must be replaced on torrent search page")
	}

	// 执行一次搜索并等待后台结果回投主线程。
	m.ts.query.Set("ubuntu")
	m.ts.runSearch()
	deadline := time.Now().Add(3 * time.Second)
	for m.ts.loading.Peek() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if tt.HasText(locales.TorrentSearchSearching()) {
		t.Fatal("search should have finished")
	}
	if !tt.HasText("ubuntu-24.04-desktop-amd64.iso") {
		t.Fatalf("result title not rendered: %v", tt.Texts())
	}
	svc.mu.Lock()
	if len(svc.calls) != 1 || svc.calls[0].Query != "ubuntu" {
		t.Fatalf("unexpected search calls: %+v", svc.calls)
	}
	svc.mu.Unlock()

	// 关闭实验室开关后自动退回主视图并隐藏搜索图标。
	GlobalSettings.TorrentSearch = false
	m.syncTorrentSearchFlag()
	tt.Frame()
	if m.torrentSearchPage.Peek() {
		t.Fatal("disabling lab switch should close torrent search page")
	}
	if _, ok := tt.Find(locales.MainToolbarTorrentSearch()); ok {
		t.Fatal("search icon should disappear after lab switch off")
	}
}

func TestSettingsLabTorrentSearchSwitchPersists(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", TorrentSearch: false})

	tt := ui.NewTester(func() { buildSettingsContent(nopClient{}, nil, nil, nil) }, 1000, 1000)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabLab()); err != nil {
		t.Fatalf("click lab tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText(locales.SettingsLabelTorrentSearch()) {
		t.Fatalf("lab pane missing torrent search switch: %v", tt.Texts())
	}
	if GlobalSettings.TorrentSearch {
		t.Fatal("switch should start unchecked")
	}
	if err := tt.Click(locales.SettingsLabelTorrentSearch()); err != nil {
		t.Fatalf("toggle torrent search switch: %v", err)
	}
	tt.Frame()
	if !GlobalSettings.TorrentSearch {
		t.Fatal("clicking torrent search switch should enable GlobalSettings.TorrentSearch")
	}
}

// TestSettingsLabTorrentSearchFilterSubOptions 覆盖实验室「内嵌 DHT 爬虫
// 引擎扩展」下的折叠子选项：总开关关闭时整组隐藏；开启后出现且默认折叠；
// 展开后成人/垃圾两个过滤开关独立写回 GlobalSettings。
func TestSettingsLabTorrentSearchFilterSubOptions(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", TorrentSearch: false})

	tt := ui.NewTester(func() { buildSettingsContent(nopClient{}, nil, nil, nil) }, 1000, 1000)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabLab()); err != nil {
		t.Fatalf("click lab tab: %v", err)
	}
	tt.Frame()
	if tt.HasText(locales.SettingsTorrentSearchFiltersLabel()) {
		t.Fatal("filter sub-options must stay hidden while torrent search is off")
	}

	// 开启搜索后折叠分组出现，但面板内容默认不挂载。
	if err := tt.Click(locales.SettingsLabelTorrentSearch()); err != nil {
		t.Fatalf("enable torrent search: %v", err)
	}
	tt.Frame()
	if !tt.HasText(locales.SettingsTorrentSearchFiltersLabel()) {
		t.Fatalf("collapsible filter group missing after enable: %v", tt.Texts())
	}
	if tt.HasText(locales.SettingsLabelTorrentSearchFilterAdult()) {
		t.Fatal("filter options should stay collapsed by default")
	}

	// 展开折叠分组，勾选两个过滤开关分别写回并持久化。
	if err := tt.Click(locales.SettingsTorrentSearchFiltersLabel()); err != nil {
		t.Fatalf("expand filter options: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText(locales.SettingsLabelTorrentSearchFilterAdult()) ||
		!tt.HasExactText(locales.SettingsLabelTorrentSearchFilterSpam()) {
		t.Fatalf("expanded group missing adult/spam switches: %v", tt.Texts())
	}
	if err := tt.Click(locales.SettingsLabelTorrentSearchFilterAdult()); err != nil {
		t.Fatalf("toggle adult filter: %v", err)
	}
	tt.Frame()
	if !GlobalSettings.TorrentSearchAdultFilter {
		t.Fatal("clicking adult filter switch should set GlobalSettings.TorrentSearchAdultFilter")
	}
	if GlobalSettings.TorrentSearchSpamFilter {
		t.Fatal("spam filter must stay independent and off")
	}
	if err := tt.Click(locales.SettingsLabelTorrentSearchFilterSpam()); err != nil {
		t.Fatalf("toggle spam filter: %v", err)
	}
	tt.Frame()
	if !GlobalSettings.TorrentSearchSpamFilter {
		t.Fatal("clicking spam filter switch should set GlobalSettings.TorrentSearchSpamFilter")
	}

	// 关闭总开关后子选项整组收起。
	if err := tt.Click(locales.SettingsLabelTorrentSearch()); err != nil {
		t.Fatalf("disable torrent search: %v", err)
	}
	tt.Frame()
	if tt.HasText(locales.SettingsTorrentSearchFiltersLabel()) {
		t.Fatal("filter sub-options must hide again when torrent search is off")
	}
}
