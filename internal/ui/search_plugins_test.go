// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/locales"
)

type pluginManagerTestSvc struct {
	nopClient
	mu        sync.Mutex
	plugins   []api.SearchPlugin
	listCalls int
	reloads   int
	imported  [][]byte
}

func (s *pluginManagerTestSvc) copyLocked() []api.SearchPlugin {
	out := make([]api.SearchPlugin, 0, len(s.plugins))
	for _, p := range s.plugins {
		p.Categories = append([]int(nil), p.Categories...)
		out = append(out, p)
	}
	return out
}

func (s *pluginManagerTestSvc) SearchPluginsList() ([]api.SearchPlugin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls++
	return s.copyLocked(), nil
}

func (s *pluginManagerTestSvc) SearchPluginsReload() ([]api.SearchPlugin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloads++
	return s.copyLocked(), nil
}

func (s *pluginManagerTestSvc) SearchPluginSetEnabled(p api.SearchPluginSetEnabledParams) ([]api.SearchPlugin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.plugins {
		if s.plugins[i].File == p.File {
			s.plugins[i].Enabled = p.Enabled
		}
	}
	return s.copyLocked(), nil
}

func (s *pluginManagerTestSvc) SearchPluginDelete(file string) ([]api.SearchPlugin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.plugins[:0]
	for _, p := range s.plugins {
		if p.File != file {
			out = append(out, p)
		}
	}
	s.plugins = out
	return s.copyLocked(), nil
}

func (s *pluginManagerTestSvc) SearchPluginImportZip(data []byte) (api.SearchPluginImportZipResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.imported = append(s.imported, append([]byte(nil), data...))
	s.plugins = append(s.plugins, api.SearchPlugin{
		File: "imported.lua", ID: "imported", Name: "Imported", Version: "1.0",
		Categories: []int{0}, Enabled: true,
	})
	return api.SearchPluginImportZipResult{Imported: []string{"imported.lua"}, Plugins: s.copyLocked()}, nil
}

func TestSettingsLabSearchPluginsManagement(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", TorrentSearch: true})

	oldWin := globalWin
	globalWin = nil
	t.Cleanup(func() { globalWin = oldWin })

	svc := &pluginManagerTestSvc{plugins: []api.SearchPlugin{{
		File: "demo.lua", ID: "demo", Name: "Demo", Version: "1.0", Description: "demo description",
		Categories: []int{0, 200}, Enabled: true,
	}}}

	// 屏蔽原生文件/确认/信息对话框，并在通道上断言导入结果。
	zipPath := filepath.Join(t.TempDir(), "plugins.zip")
	if err := os.WriteFile(zipPath, []byte("zip-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldOpen := openFileDialog
	openFileDialog = func(opts mygo.OpenDialogOptions) ([]string, error) {
		if len(opts.Filters) == 0 || len(opts.Filters[0].Extensions) == 0 || opts.Filters[0].Extensions[0] != "zip" {
			t.Errorf("unexpected open dialog filters: %+v", opts.Filters)
		}
		return []string{zipPath}, nil
	}
	t.Cleanup(func() { openFileDialog = oldOpen })

	oldConfirm := showConfirmDialog
	showConfirmDialog = func(parent *mygo.Window, title, message, confirmText string, onConfirm func()) {
		if onConfirm != nil {
			onConfirm()
		}
	}
	t.Cleanup(func() { showConfirmDialog = oldConfirm })

	infoCh := make(chan string, 1)
	oldInfo := showInfoDialog
	showInfoDialog = func(parent *mygo.Window, title, message string) {
		infoCh <- message
	}
	t.Cleanup(func() { showInfoDialog = oldInfo })

	tt := ui.NewTester(func() { buildSettingsContent(svc, nil, nil, nil) }, 1100, 1600)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabLab()); err != nil {
		t.Fatalf("click lab tab: %v", err)
	}
	waitFor(t, "plugin list loaded", func() bool {
		tt.Frame()
		return tt.HasText("Demo v1.0") && tt.HasText(locales.SettingsSearchPluginsStatusEnabled()) &&
			tt.HasText("demo description")
	})
	if !tt.HasText(locales.SettingsSearchPluginsDesc()) {
		t.Fatalf("plugin manager description missing: %v", tt.Texts())
	}

	// 停用插件。
	if err := tt.Click(locales.SettingsSearchPluginsDisableBtn()); err != nil {
		t.Fatalf("click disable plugin: %v", err)
	}
	waitFor(t, "plugin disabled", func() bool {
		tt.Frame()
		return tt.HasText(locales.SettingsSearchPluginsStatusDisabled()) &&
			tt.HasText(locales.SettingsSearchPluginsEnableBtn())
	})

	// 重新加载。
	if err := tt.Click(locales.SettingsSearchPluginsReloadBtn()); err != nil {
		t.Fatalf("click reload plugins: %v", err)
	}
	waitFor(t, "plugins reloaded", func() bool {
		svc.mu.Lock()
		defer svc.mu.Unlock()
		return svc.reloads == 1
	})

	// 删除插件（确认对话框直接确认）。
	if err := tt.Click(locales.SettingsSearchPluginsDeleteBtn()); err != nil {
		t.Fatalf("click delete plugin: %v", err)
	}
	waitFor(t, "plugin deleted", func() bool {
		tt.Frame()
		return tt.HasText(locales.SettingsSearchPluginsEmpty())
	})

	// 导入本地 zip：文件经 RPC 交给引擎，并展示导入结果。
	if err := tt.Click(locales.SettingsSearchPluginsImportBtn()); err != nil {
		t.Fatalf("click import plugins: %v", err)
	}
	select {
	case msg := <-infoCh:
		if !strings.Contains(msg, "imported.lua") {
			t.Fatalf("import info message = %q", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("import done dialog was not shown")
	}
	waitFor(t, "imported plugin visible", func() bool {
		tt.Frame()
		return tt.HasText("Imported v1.0")
	})
	svc.mu.Lock()
	if len(svc.imported) != 1 || string(svc.imported[0]) != "zip-bytes" {
		t.Fatalf("imported payloads=%q", svc.imported)
	}
	svc.mu.Unlock()

	// 关闭种子搜索总开关后插件管理区隐藏。
	if err := tt.Click(locales.SettingsLabelTorrentSearch()); err != nil {
		t.Fatalf("disable torrent search: %v", err)
	}
	tt.Frame()
	if tt.HasText(locales.SettingsSearchPluginsLabel()) {
		t.Fatal("plugin manager should hide when torrent search is off")
	}
}
