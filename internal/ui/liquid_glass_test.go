// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/internal/store"
	"letgo/locales"
)

// TestGlassThemeAppearanceHasNoGlassSwitch 校验玻璃已作为独立主题并入
// 「外观 → 主题」选择，设置页不再有单独的 Liquid Glass 开关。
func TestGlassThemeAppearanceHasNoGlassSwitch(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	themeTestSetTheme(t, api.ThemeDefault, false)
	svc := &recordingSvc{}
	tt := ui.NewTester(func() { buildSettingsContent(svc, nil, nil, nil) }, 1000, 1400)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabAppearance()); err != nil {
		t.Fatalf("click appearance tab: %v", err)
	}
	tt.Frame()

	if tt.HasExactText("Liquid Glass") {
		t.Fatalf("appearance pane still has the old Liquid Glass switch label; texts = %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleSwitch, "Liquid Glass"); ok {
		t.Fatal("Liquid Glass must be a theme, not a toggle switch")
	}

	// 主题下拉框里能选择玻璃。
	if err := tt.Click(locales.SettingsThemeDefault()); err != nil {
		t.Fatalf("open theme select: %v", err)
	}
	if err := tt.Click(locales.SettingsThemeGlass()); err != nil {
		t.Fatalf("choose Glass theme: %v", err)
	}
	tt.Frame()
	tt.Frame()

	if GlobalSettings.Theme != api.ThemeGlass {
		t.Fatalf("GlobalSettings.Theme = %q, want glass", GlobalSettings.Theme)
	}
	if currentThemeStyle() != api.ThemeGlass {
		t.Fatalf("currentThemeStyle() = %q, want glass", currentThemeStyle())
	}
	if got := svc.saved.Load(); got != 1 {
		t.Fatalf("SaveSettings calls = %d, want 1", got)
	}
}

func TestGlassThemeMainViewRenders(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	for _, night := range []bool{false, true} {
		t.Run(map[bool]string{false: "day", true: "night"}[night], func(t *testing.T) {
			themeTestSetTheme(t, api.ThemeGlass, night)
			m := newShellOnlyMainWindow(t)
			tt := ui.NewTester(func() { m.view() }, 1000, 640)
			tt.Frame()
			for _, label := range []string{
				locales.MainToolbarNew(),
				locales.MainToolbarSettings(),
				locales.MainFilterAll(),
			} {
				if _, ok := tt.Find(label); !ok {
					t.Errorf("glass theme main view is missing %q", label)
				}
			}
			if len(tt.Image().Pix) == 0 {
				t.Fatal("glass theme main view rendered an empty image")
			}
		})
	}
}

func TestGlassThemeWindowRenders(t *testing.T) {
	themeTestReset(t)
	for _, night := range []bool{false, true} {
		themeTestSetTheme(t, api.ThemeGlass, night)
		tt := ui.NewTester(func() {
			liquidGlassWindow(func() {
				ui.Text("Inside glass")
			})
		}, 400, 300)
		tt.Frame()
		if !tt.HasText("Inside glass") {
			t.Fatalf("glass window content missing (night=%v); texts = %q", night, tt.Texts())
		}
		if len(tt.Image().Pix) == 0 {
			t.Fatalf("glass window rendered an empty image (night=%v)", night)
		}
	}
}

func TestGlassThemeSettingPersistsAcrossTransports(t *testing.T) {
	for _, tr := range testTransports {
		t.Run(tr, func(t *testing.T) {
			env := startUIE2E(t, tr, store.Settings{
				DefaultSaveDir: t.TempDir(),
				Language:       "en",
				Theme:          string(api.ThemeGlass),
				NightMode:      true,
			})
			if got := env.client.Settings().Theme; got != api.ThemeGlass {
				t.Fatalf("%s 握手设置丢失 Theme=glass，got %q", tr, got)
			}
			if !env.client.Settings().NightMode {
				t.Fatalf("%s 握手设置丢失 NightMode=true", tr)
			}
			snap := env.client.Settings()
			snap.Theme = api.ThemeDefault
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings(default): %v", err)
			}
			if got := env.client.Settings().Theme; got != api.ThemeDefault {
				t.Fatalf("%s SaveSettings(default) 后快照 Theme = %q", tr, got)
			}
		})
	}
}
