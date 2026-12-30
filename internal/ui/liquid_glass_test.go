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

func TestSettingsAppearanceLiquidGlassToggle(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", LiquidGlass: false})
	svc := &recordingSvc{}
	tt := ui.NewTester(func() { buildSettingsContent(svc, nil, nil, nil) }, 1000, 1000)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabAppearance()); err != nil {
		t.Fatalf("click appearance tab: %v", err)
	}
	tt.Frame()

	if !tt.HasExactText(locales.SettingsLabelLiquidGlass()) {
		t.Fatalf("appearance pane is missing %q; texts = %q", locales.SettingsLabelLiquidGlass(), tt.Texts())
	}
	if !tt.HasText(locales.SettingsLiquidGlassDesc()) {
		t.Errorf("appearance pane is missing description %q", locales.SettingsLiquidGlassDesc())
	}
	info, ok := tt.AccessByRole(ui.RoleSwitch, locales.SettingsLabelLiquidGlass())
	if !ok || info.Checked {
		t.Fatalf("liquid glass switch = %+v, ok=%v; want unchecked", info, ok)
	}

	if err := tt.Click(locales.SettingsLabelLiquidGlass()); err != nil {
		t.Fatalf("click liquid glass switch on: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !GlobalSettings.LiquidGlass {
		t.Fatal("enabling liquid glass did not persist to GlobalSettings")
	}
	if got := svc.saved.Load(); got != 1 {
		t.Fatalf("SaveSettings calls = %d, want 1", got)
	}
	if info, ok := tt.AccessByRole(ui.RoleSwitch, locales.SettingsLabelLiquidGlass()); !ok || !info.Checked {
		t.Fatalf("liquid glass switch = %+v, ok=%v; want checked", info, ok)
	}

	if err := tt.Click(locales.SettingsLabelLiquidGlass()); err != nil {
		t.Fatalf("click liquid glass switch off: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if GlobalSettings.LiquidGlass {
		t.Fatal("disabling liquid glass did not persist to GlobalSettings")
	}
	if got := svc.saved.Load(); got != 2 {
		t.Fatalf("SaveSettings calls = %d, want 2", got)
	}
}

func TestLiquidGlassMainViewRenders(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", LiquidGlass: true})
	m := newShellOnlyMainWindow(t)
	tt := ui.NewTester(func() { m.view() }, 1000, 640)
	tt.Frame()
	for _, label := range []string{
		locales.MainToolbarNew(),
		locales.MainToolbarSettings(),
		locales.MainFilterAll(),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("liquid glass main view is missing %q", label)
		}
	}
	if len(tt.Image().Pix) == 0 {
		t.Fatal("liquid glass main view rendered an empty image")
	}
}

func TestLiquidGlassSettingsToggleUpdatesLiveSignal(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", LiquidGlass: false})
	m := newShellOnlyMainWindow(t)
	m.liquidGlass = ui.NewSignal(false)
	m.svc = &recordingSvc{}
	tt := ui.NewTester(func() { m.view() }, 1000, 900)
	tt.Frame()
	m.settingsPage.Set(true)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabAppearance()); err != nil {
		t.Fatalf("click appearance tab: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.SettingsLabelLiquidGlass()); err != nil {
		t.Fatalf("click liquid glass switch: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !m.liquidGlass.Peek() {
		t.Fatal("liquid glass signal did not update after toggling in settings")
	}
}

func TestLiquidGlassWindowRenders(t *testing.T) {
	settingsTestSettings(t, api.Settings{LiquidGlass: true})
	tt := ui.NewTester(func() {
		liquidGlassWindow(func() {
			ui.Text("Inside glass")
		})
	}, 400, 300)
	tt.Frame()
	if !tt.HasText("Inside glass") {
		t.Fatalf("glass window content missing; texts = %q", tt.Texts())
	}
}

func TestLiquidGlassSettingPersistsAcrossTransports(t *testing.T) {
	for _, tr := range testTransports {
		t.Run(tr, func(t *testing.T) {
			env := startUIE2E(t, tr, store.Settings{
				DefaultSaveDir: t.TempDir(),
				Language:       "en",
				LiquidGlass:    true,
			})
			if !env.client.Settings().LiquidGlass {
				t.Fatalf("%s 握手设置丢失 LiquidGlass=true", tr)
			}
			snap := env.client.Settings()
			snap.LiquidGlass = false
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings(false): %v", err)
			}
			if env.client.Settings().LiquidGlass {
				t.Fatalf("%s SaveSettings(false) 后快照仍为 true", tr)
			}
			snap.LiquidGlass = true
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings(true): %v", err)
			}
			if !env.client.Settings().LiquidGlass {
				t.Fatalf("%s SaveSettings(true) 后快照仍为 false", tr)
			}
		})
	}
}
