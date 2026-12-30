// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/internal/store"
	"letgo/locales"
)

// themeTestReset 保存并在用例结束后还原主题信号、mygo 外观源下发桩。
func themeTestReset(t *testing.T) {
	t.Helper()
	prevMode := themeModeSignal.Peek()
	prevReady, prevSet := appThemeSourceReady, setAppThemeSource
	t.Cleanup(func() {
		if themeModeSignal.Peek() != prevMode {
			themeModeSignal.Set(prevMode)
		}
		appThemeSourceReady, setAppThemeSource = prevReady, prevSet
	})
}

// themeTestSetMode 把测试进程的主题信号与 GlobalSettings 对齐到 mode，
// 不触发跨线程的 mygo.Theme.SetSource（无头测试没有事件循环）。
func themeTestSetMode(t *testing.T, mode api.ThemeMode) {
	t.Helper()
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", ThemeMode: mode})
	syncThemeMode(string(mode))
}

func TestNormalizeThemeMode(t *testing.T) {
	cases := map[string]api.ThemeMode{
		"":              api.ThemeModeSystem,
		"system":        api.ThemeModeSystem,
		"light":         api.ThemeModeLight,
		"dark":          api.ThemeModeDark,
		"macos-light":   api.ThemeModeMacOSLight,
		"macos-dark":    api.ThemeModeMacOSDark,
		"win2000":       api.ThemeModeWin2000,
		" Win2000 ":     api.ThemeModeWin2000,
		"unknown-theme": api.ThemeModeSystem,
		"MACOS-DARK":    api.ThemeModeMacOSDark,
	}
	for in, want := range cases {
		if got := api.NormalizeThemeMode(in); got != want {
			t.Errorf("NormalizeThemeMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestThemeForModePalettes(t *testing.T) {
	light := themeForMode(api.ThemeModeLight)
	if light == nil || light.Dark || light.Background != s.Hex("#ffffff") || light.Accent != s.Hex("#2563eb") {
		t.Fatalf("default light theme = %+v, want mygo LightTheme", light)
	}
	dark := themeForMode(api.ThemeModeDark)
	if dark == nil || !dark.Dark || dark.Background != s.Hex("#18181b") {
		t.Fatalf("default dark theme = %+v, want mygo DarkTheme", dark)
	}
	if themeForMode(api.ThemeModeSystem) != nil {
		t.Fatal("system mode should follow system via SetThemes(nil, nil), not a fixed theme")
	}

	macLight := themeForMode(api.ThemeModeMacOSLight)
	if macLight == nil || macLight.Dark {
		t.Fatalf("macOS light theme = %+v, want light theme", macLight)
	}
	if macLight.Accent != s.Hex("#007aff") || macLight.Background != s.Hex("#ececec") || macLight.FontSize != 13 {
		t.Errorf("macOS 10.15 light theme = %+v, want Catalina blue/grey/13pt", macLight)
	}
	macDark := themeForMode(api.ThemeModeMacOSDark)
	if macDark == nil || !macDark.Dark {
		t.Fatalf("macOS dark theme = %+v, want dark theme", macDark)
	}
	if macDark.Accent != s.Hex("#0a84ff") || macDark.Background != s.Hex("#1e1e1e") || macDark.FontSize != 13 {
		t.Errorf("macOS 10.15 dark theme = %+v, want Catalina dark blue/grey/13pt", macDark)
	}

	w2k := themeForMode(api.ThemeModeWin2000)
	if w2k == nil || w2k.Dark {
		t.Fatalf("win2000 theme = %+v, want light classic theme", w2k)
	}
	if w2k.Radius != 0 || w2k.Font != "Tahoma" || w2k.FontSize != 12 {
		t.Errorf("win2000 metrics = %+v, want square corners, Tahoma 12", w2k)
	}
	if w2k.Background != s.Hex("#d4d0c8") || w2k.Accent != s.Hex("#0a246a") {
		t.Errorf("win2000 colors = bg %v accent %v, want classic silver/navy", w2k.Background, w2k.Accent)
	}
	if w2k.Inverse != s.Hex("#ffffe1") || w2k.InverseText != s.Hex("#000000") {
		t.Errorf("win2000 tooltip colors = %v/%v, want classic pale yellow", w2k.Inverse, w2k.InverseText)
	}
	if !w2k.ScrollbarStyle.Square {
		t.Error("win2000 scrollbar should be square")
	}
}

func TestThemeModeOptionsAndPreviewThemes(t *testing.T) {
	settingsTestLocale(t, "en")
	opts, labelToMode := themeModeOptions()
	wantLabels := []string{
		locales.SettingsThemeSystem(),
		locales.SettingsThemeLight(),
		locales.SettingsThemeDark(),
		locales.SettingsThemeMacOSLight(),
		locales.SettingsThemeMacOSDark(),
		locales.SettingsThemeWin2000(),
	}
	if !slices.Equal(opts, wantLabels) {
		t.Fatalf("theme options = %v, want %v", opts, wantLabels)
	}
	for _, m := range api.AllThemeModes() {
		lbl := themeModeLabel(m)
		if got, ok := labelToMode[lbl]; !ok || got != m {
			t.Fatalf("labelToMode[%q] = %q ok=%v, want %q", lbl, got, ok, m)
		}
	}
	if got := len(previewThemesForMode(api.ThemeModeSystem)); got != 2 {
		t.Fatalf("system preview cards = %d, want 2 (light + dark)", got)
	}
	for _, m := range []api.ThemeMode{api.ThemeModeLight, api.ThemeModeDark, api.ThemeModeMacOSLight, api.ThemeModeMacOSDark, api.ThemeModeWin2000} {
		if got := len(previewThemesForMode(m)); got != 1 {
			t.Fatalf("%s preview cards = %d, want 1", m, got)
		}
	}
}

func TestWindowThemeEffectAppliesSelectedTheme(t *testing.T) {
	themeTestReset(t)
	themeTestSetMode(t, api.ThemeModeWin2000)

	tt := ui.NewTester(func() {
		windowThemeEffect()
		ui.Text(func() string {
			th := ui.Current().Theme()
			return fmt.Sprintf("dark=%v radius=%g font=%s", th.Dark, th.Radius, th.Font)
		})
	}, 420, 220)
	tt.Frame()
	if !tt.HasText("dark=false radius=0 font=Tahoma") {
		t.Fatalf("win2000 window theme not applied; texts = %q", tt.Texts())
	}

	syncThemeMode(string(api.ThemeModeMacOSDark))
	tt.Frame()
	if !tt.HasText("dark=true radius=6 font=") {
		t.Fatalf("macOS dark window theme not applied; texts = %q", tt.Texts())
	}

	// 跟随系统：切回 system 后由 mygo 默认浅/深色主题跟随系统外观。
	syncThemeMode(string(api.ThemeModeSystem))
	tt.Frame()
	tt.SetDark(false)
	tt.Frame()
	if !tt.HasText("dark=false radius=6 font=") {
		t.Fatalf("system light window theme not applied; texts = %q", tt.Texts())
	}
	tt.SetDark(true)
	tt.Frame()
	if !tt.HasText("dark=true radius=6 font=") {
		t.Fatalf("system dark window theme not applied; texts = %q", tt.Texts())
	}
}

func TestSettingsAppearanceThemeSelectAppliesAndPersists(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", ThemeMode: api.ThemeModeSystem})
	syncThemeMode(string(api.ThemeModeSystem))

	var sources []mygo.ThemeSource
	appThemeSourceReady = func() bool { return true }
	setAppThemeSource = func(src mygo.ThemeSource) { sources = append(sources, src) }

	svc := &recordingSvc{}
	tt := ui.NewTester(func() { buildSettingsContent(svc, nil, nil, nil) }, 1000, 1400)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabAppearance()); err != nil {
		t.Fatalf("click appearance tab: %v", err)
	}
	tt.Frame()

	for _, lbl := range []string{
		locales.SettingsLabelTheme(),
		locales.SettingsLabelLiquidGlass(),
		locales.SettingsThemePreview(),
	} {
		if !tt.HasExactText(lbl) {
			t.Errorf("appearance pane is missing %q", lbl)
		}
	}
	if !tt.HasText(locales.SettingsThemePreviewSample()) {
		t.Error("appearance pane is missing the theme preview card")
	}

	// 打开主题下拉框并选择 macOS 10.15 夜间。
	if err := tt.Click(locales.SettingsThemeSystem()); err != nil {
		t.Fatalf("open theme select: %v", err)
	}
	if err := tt.Click(locales.SettingsThemeMacOSDark()); err != nil {
		t.Fatalf("choose macOS dark: %v", err)
	}
	tt.Frame()
	tt.Frame()

	if got := GlobalSettings.ThemeMode; got != api.ThemeModeMacOSDark {
		t.Fatalf("GlobalSettings.ThemeMode = %q, want macos-dark", got)
	}
	if got := themeModeSignal.Peek(); got != string(api.ThemeModeMacOSDark) {
		t.Fatalf("themeModeSignal = %q, want macos-dark", got)
	}
	if len(sources) == 0 || sources[len(sources)-1] != mygo.ThemeDark {
		t.Fatalf("mygo theme source = %v, want ThemeDark for macOS dark", sources)
	}
	if got := svc.saved.Load(); got != 1 {
		t.Fatalf("SaveSettings calls = %d, want 1", got)
	}
}

func TestSettingsAppearanceThemePreviewRendersForEveryMode(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	for _, mode := range api.AllThemeModes() {
		t.Run(string(mode), func(t *testing.T) {
			themeTestSetMode(t, mode)
			tt := ui.NewTester(func() { buildThemePreview() }, 640, 220)
			tt.Frame()
			if !tt.HasText(locales.SettingsThemePreviewSample()) {
				t.Fatalf("theme %s preview missing sample text", mode)
			}
			if _, ok := tt.Find(locales.CommonOk()); !ok {
				t.Fatalf("theme %s preview missing primary button", mode)
			}
			wantCards := 1
			if mode == api.ThemeModeSystem {
				wantCards = 2
			}
			if got := exactTextCount(tt, locales.SettingsThemePreviewSample()); got != wantCards {
				t.Fatalf("theme %s preview cards = %d, want %d", mode, got, wantCards)
			}
			if len(tt.Image().Pix) == 0 {
				t.Fatalf("theme %s preview rendered empty image", mode)
			}
		})
	}
}

func TestSettingsLabNoLongerShowsLiquidGlass(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", LiquidGlass: false})
	tt := ui.NewTester(func() { buildSettingsContent(nil, nil, nil, nil) }, 1000, 1000)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabLab()); err != nil {
		t.Fatalf("click lab tab: %v", err)
	}
	tt.Frame()
	if tt.HasExactText(locales.SettingsLabelLiquidGlass()) {
		t.Fatal("lab pane still shows the liquid glass switch; it should live in Appearance")
	}
	if !tt.HasText(locales.SettingsLabGlassMovedHint()) {
		t.Errorf("lab pane missing moved hint %q", locales.SettingsLabGlassMovedHint())
	}
}

func TestWin2000ThemeUsesSquareCustomRadii(t *testing.T) {
	themeTestReset(t)
	themeTestSetMode(t, api.ThemeModeWin2000)
	tt := ui.NewTester(func() {
		windowThemeEffect()
		ui.Text(func() string {
			return fmt.Sprintf("control=%g card=%g", themeControlRadius(6), themeCardRadius(16))
		})
	}, 320, 160)
	tt.Frame()
	if !tt.HasText("control=0 card=0") {
		t.Fatalf("win2000 custom radii not square; texts = %q", tt.Texts())
	}

	syncThemeMode(string(api.ThemeModeMacOSLight))
	tt.Frame()
	if !tt.HasText("control=6 card=10.4") {
		t.Fatalf("macOS custom radii = %q, want control=6 card=10.4", tt.Texts())
	}
}

func TestThemeModeSettingPersistsAcrossTransports(t *testing.T) {
	for _, tr := range testTransports {
		t.Run(tr, func(t *testing.T) {
			env := startUIE2E(t, tr, store.Settings{
				DefaultSaveDir: t.TempDir(),
				Language:       "en",
				ThemeMode:      string(api.ThemeModeMacOSDark),
			})
			if got := env.client.Settings().ThemeMode; got != api.ThemeModeMacOSDark {
				t.Fatalf("%s 握手设置 ThemeMode = %q, want macos-dark", tr, got)
			}
			snap := env.client.Settings()
			snap.ThemeMode = api.ThemeModeWin2000
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings(win2000): %v", err)
			}
			if got := env.client.Settings().ThemeMode; got != api.ThemeModeWin2000 {
				t.Fatalf("%s SaveSettings(win2000) 后快照 = %q", tr, got)
			}
			snap.ThemeMode = api.ThemeModeMacOSLight
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings(macos-light): %v", err)
			}
			if got := env.client.Settings().ThemeMode; got != api.ThemeModeMacOSLight {
				t.Fatalf("%s SaveSettings(macos-light) 后快照 = %q", tr, got)
			}
		})
	}
}
