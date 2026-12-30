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
	prevStyle := themeStyleSignal.Peek()
	prevNight := themeNightSignal.Peek()
	prevReady, prevSet := appThemeSourceReady, setAppThemeSource
	t.Cleanup(func() {
		if themeStyleSignal.Peek() != prevStyle {
			themeStyleSignal.Set(prevStyle)
		}
		if themeNightSignal.Peek() != prevNight {
			themeNightSignal.Set(prevNight)
		}
		appThemeSourceReady, setAppThemeSource = prevReady, prevSet
	})
}

// themeTestSetTheme 把测试进程的主题信号与 GlobalSettings 对齐到指定样式与
// 日夜模式，不触发跨线程的 mygo.Theme.SetSource。
func themeTestSetTheme(t *testing.T, theme api.Theme, night bool) {
	t.Helper()
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp", Theme: theme, NightMode: night})
	syncTheme(theme, night)
}

func TestNormalizeTheme(t *testing.T) {
	cases := map[string]api.Theme{
		"":              api.ThemeDefault,
		"default":       api.ThemeDefault,
		"macos":         api.ThemeMacOS,
		"win2000":       api.ThemeWin2000,
		"glass":         api.ThemeGlass,
		" Glass ":       api.ThemeGlass,
		"gtk":           api.ThemeGTK,
		"GTK":           api.ThemeGTK,
		"kde":           api.ThemeKDE,
		"KDE":           api.ThemeKDE,
		"MACOS":         api.ThemeMacOS,
		"system":        api.ThemeDefault,
		"unknown-theme": api.ThemeDefault,
	}
	for in, want := range cases {
		if got := api.NormalizeTheme(in); got != want {
			t.Errorf("NormalizeTheme(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestThemeBasePalettes 锁定四个主题样式各自的日/夜两套基础配色。
func TestThemeBasePalettes(t *testing.T) {
	cases := []struct {
		theme    api.Theme
		night    bool
		dark     bool
		radius   float32
		font     string
		accent   s.Color
		bg       s.Color
		checkBg  bool
		scrollSq bool
	}{
		{api.ThemeDefault, false, false, 6, "", s.Hex("#2563eb"), s.Hex("#ffffff"), true, false},
		{api.ThemeDefault, true, true, 6, "", s.Hex("#3b82f6"), s.Hex("#18181b"), true, false},
		{api.ThemeMacOS, false, false, 6, "", s.Hex("#007aff"), s.Hex("#ececec"), true, false},
		{api.ThemeMacOS, true, true, 6, "", s.Hex("#0a84ff"), s.Hex("#1e1e1e"), true, false},
		{api.ThemeWin2000, false, false, 0, "Tahoma", s.Hex("#0a246a"), s.Hex("#d4d0c8"), true, true},
		{api.ThemeWin2000, true, true, 0, "Tahoma", s.Hex("#0a246a"), s.Hex("#252525"), true, true},
		{api.ThemeGlass, false, false, 10, "", s.Hex("#2563eb"), s.Hex("#e9eef7"), true, false},
		{api.ThemeGlass, true, true, 10, "", s.Hex("#3b82f6"), s.Hex("#12151c"), true, false},
		{api.ThemeGTK, false, false, 6, "", s.Hex("#3584e4"), s.Hex("#fafafa"), true, false},
		{api.ThemeGTK, true, true, 6, "", s.Hex("#3584e4"), s.Hex("#242424"), true, false},
		{api.ThemeKDE, false, false, 4, "", s.Hex("#3daee9"), s.Hex("#eff0f1"), true, false},
		{api.ThemeKDE, true, true, 4, "", s.Hex("#3daee9"), s.Hex("#232629"), true, false},
	}
	for _, c := range cases {
		got := baseThemeFor(c.theme, c.night)
		label := fmt.Sprintf("%s/night=%v", c.theme, c.night)
		if got == nil {
			t.Fatalf("%s: baseThemeFor returned nil", label)
		}
		if got.Dark != c.dark {
			t.Errorf("%s: Dark = %v, want %v", label, got.Dark, c.dark)
		}
		if got.Radius != c.radius {
			t.Errorf("%s: Radius = %g, want %g", label, got.Radius, c.radius)
		}
		if got.Font != c.font {
			t.Errorf("%s: Font = %q, want %q", label, got.Font, c.font)
		}
		if got.Accent != c.accent {
			t.Errorf("%s: Accent = %v, want %v", label, got.Accent, c.accent)
		}
		if c.checkBg && got.Background != c.bg {
			t.Errorf("%s: Background = %v, want %v", label, got.Background, c.bg)
		}
		if got.ScrollbarStyle.Square != c.scrollSq {
			t.Errorf("%s: ScrollbarStyle.Square = %v, want %v", label, got.ScrollbarStyle.Square, c.scrollSq)
		}
	}
	w2kDay := baseThemeFor(api.ThemeWin2000, false)
	if w2kDay.FontSize != 12 || w2kDay.Inverse != s.Hex("#ffffe1") || w2kDay.InverseText != s.Hex("#000000") {
		t.Errorf("win2000 day classic details = %+v", w2kDay)
	}
	macDay := baseThemeFor(api.ThemeMacOS, false)
	if macDay.FontSize != 13 || macDay.FocusRingWidth != 3 {
		t.Errorf("macOS 10.15 details = %+v", macDay)
	}
}

func TestThemeOptions(t *testing.T) {
	settingsTestLocale(t, "en")
	opts, labelToTheme := themeOptions()
	want := []string{
		locales.SettingsThemeDefault(),
		locales.SettingsThemeMacOS(),
		locales.SettingsThemeWin2000(),
		locales.SettingsThemeGlass(),
		locales.SettingsThemeGTK(),
		locales.SettingsThemeKDE(),
	}
	if !slices.Equal(opts, want) {
		t.Fatalf("theme options = %v, want %v", opts, want)
	}
	for _, th := range api.AllThemes() {
		lbl := themeLabel(th)
		if got, ok := labelToTheme[lbl]; !ok || got != th {
			t.Fatalf("labelToTheme[%q] = %q ok=%v, want %q", lbl, got, ok, th)
		}
	}
}

func TestWindowThemeEffectAppliesThemeAndDayNight(t *testing.T) {
	themeTestReset(t)

	render := func(theme api.Theme, night bool) []string {
		themeTestSetTheme(t, theme, night)
		tt := ui.NewTester(func() {
			windowThemeEffect()
			ui.Text(func() string {
				th := ui.Current().Theme()
				return fmt.Sprintf("dark=%v radius=%g font=%s bg=%v", th.Dark, th.Radius, th.Font, th.Background)
			})
		}, 420, 220)
		tt.Frame()
		return tt.Texts()
	}

	// 同一主题在日/夜间按钮切换时切换到对应的日夜配色。
	texts := render(api.ThemeWin2000, false)
	if !slices.Contains(texts, "dark=false radius=0 font=Tahoma bg="+fmt.Sprint(s.Hex("#d4d0c8"))) {
		t.Errorf("win2000 day window theme not applied; texts = %q", texts)
	}
	texts = render(api.ThemeWin2000, true)
	if !slices.Contains(texts, "dark=true radius=0 font=Tahoma bg="+fmt.Sprint(s.Hex("#252525"))) {
		t.Errorf("win2000 night window theme not applied; texts = %q", texts)
	}
	texts = render(api.ThemeMacOS, true)
	if !slices.Contains(texts, "dark=true radius=6 font= bg="+fmt.Sprint(s.Hex("#1e1e1e"))) {
		t.Errorf("macOS night window theme not applied; texts = %q", texts)
	}
	texts = render(api.ThemeMacOS, false)
	if !slices.Contains(texts, "dark=false radius=6 font= bg="+fmt.Sprint(s.Hex("#ececec"))) {
		t.Errorf("macOS day window theme not applied; texts = %q", texts)
	}
	texts = render(api.ThemeGlass, true)
	if !slices.Contains(texts, "dark=true radius=10 font= bg="+fmt.Sprint(s.Hex("#12151c"))) {
		t.Errorf("glass night window theme not applied; texts = %q", texts)
	}
	texts = render(api.ThemeGTK, true)
	if !slices.Contains(texts, "dark=true radius=6 font= bg="+fmt.Sprint(s.Hex("#242424"))) {
		t.Errorf("GTK night window theme not applied; texts = %q", texts)
	}
	texts = render(api.ThemeKDE, false)
	if !slices.Contains(texts, "dark=false radius=4 font= bg="+fmt.Sprint(s.Hex("#eff0f1"))) {
		t.Errorf("KDE day window theme not applied; texts = %q", texts)
	}
	texts = render(api.ThemeDefault, true)
	if !slices.Contains(texts, "dark=true radius=6 font= bg="+fmt.Sprint(s.Hex("#18181b"))) {
		t.Errorf("default night window theme not applied; texts = %q", texts)
	}
}

// TestAllThemesFollowSystemAccent 锁定所有主题（含各主题的日/夜两套）都像
// 「跟随系统」默认主题一样获取桌面强调色，并在系统强调色变化时即时跟随。
func TestAllThemesFollowSystemAccent(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	accentA := s.Hex("#ff00aa")
	accentB := s.Hex("#00c389")

	for _, theme := range api.AllThemes() {
		for _, night := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s-night=%v", theme, night), func(t *testing.T) {
				themeTestSetTheme(t, theme, night)
				tt := ui.NewTesterWith(func() {
					windowThemeEffect()
					ui.Text(func() string {
						th := ui.Current().Theme()
						return fmt.Sprintf("accent=%v/%v", th.Accent == accentA, th.Accent == accentB)
					})
				}, 360, 200, ui.TesterOptions{Preferences: ui.Preferences{Accent: accentA}})
				tt.Frame()
				if !tt.HasText("accent=true/false") {
					t.Fatalf("theme %s night=%v did not take system accent A; texts = %q", theme, night, tt.Texts())
				}
				tt.SetPreferences(ui.Preferences{Accent: accentB})
				tt.Frame()
				if !tt.HasText("accent=false/true") {
					t.Fatalf("theme %s night=%v did not follow accent change to B; texts = %q", theme, night, tt.Texts())
				}
			})
		}
	}
}

func TestSettingsAppearanceThemeAndDayNightControls(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	themeTestSetTheme(t, api.ThemeDefault, false)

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
		locales.SettingsLabelDayNight(),
	} {
		if !tt.HasExactText(lbl) {
			t.Errorf("appearance pane is missing %q", lbl)
		}
	}

	// 1) 主题下拉框选择 macOS 10.15：保留当前日间模式，同时把进程外观源设为浅色。
	if err := tt.Click(locales.SettingsThemeDefault()); err != nil {
		t.Fatalf("open theme select: %v", err)
	}
	if err := tt.Click(locales.SettingsThemeMacOS()); err != nil {
		t.Fatalf("choose macOS theme: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if got := GlobalSettings.Theme; got != api.ThemeMacOS {
		t.Fatalf("GlobalSettings.Theme = %q, want macos", got)
	}
	if got := currentThemeStyle(); got != api.ThemeMacOS {
		t.Fatalf("currentThemeStyle() = %q, want macos", got)
	}
	if len(sources) == 0 || sources[len(sources)-1] != mygo.ThemeLight {
		t.Fatalf("mygo theme source = %v, want ThemeLight for day mode", sources)
	}
	if got := svc.saved.Load(); got != 1 {
		t.Fatalf("SaveSettings calls = %d, want 1", got)
	}

	// 2) 独立的日夜模式按钮切到夜间：主题样式不变，切到该主题的夜间配色。
	if err := tt.Click(locales.SettingsThemeNight()); err != nil {
		t.Fatalf("click night button: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !GlobalSettings.NightMode {
		t.Fatal("clicking Night did not set GlobalSettings.NightMode")
	}
	if got := GlobalSettings.Theme; got != api.ThemeMacOS {
		t.Fatalf("day/night button changed theme = %q, want macos kept", got)
	}
	if !themeNightSignal.Peek() {
		t.Fatal("themeNightSignal not updated after clicking Night")
	}
	if len(sources) == 0 || sources[len(sources)-1] != mygo.ThemeDark {
		t.Fatalf("mygo theme source = %v, want ThemeDark for night mode", sources)
	}
	if got := svc.saved.Load(); got != 2 {
		t.Fatalf("SaveSettings calls = %d, want 2", got)
	}

	// 3) 再切回日间。
	if err := tt.Click(locales.SettingsThemeDay()); err != nil {
		t.Fatalf("click day button: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if GlobalSettings.NightMode {
		t.Fatal("clicking Day did not clear GlobalSettings.NightMode")
	}
	if got := svc.saved.Load(); got != 3 {
		t.Fatalf("SaveSettings calls = %d, want 3", got)
	}
}

func TestSettingsLabNoLongerShowsLiquidGlass(t *testing.T) {
	settingsTestLocale(t, "en")
	settingsTestSettings(t, api.Settings{DefaultSaveDir: "/tmp"})
	tt := ui.NewTester(func() { buildSettingsContent(nil, nil, nil, nil) }, 1000, 1000)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabLab()); err != nil {
		t.Fatalf("click lab tab: %v", err)
	}
	tt.Frame()
	if tt.HasExactText("Liquid Glass") {
		t.Fatal("lab pane still shows the old liquid glass switch; glass is now a theme")
	}
	if !tt.HasText(locales.SettingsLabGlassMovedHint()) {
		t.Errorf("lab pane missing moved hint %q", locales.SettingsLabGlassMovedHint())
	}
}

func TestWin2000ThemeUsesSquareCustomRadii(t *testing.T) {
	themeTestReset(t)
	themeTestSetTheme(t, api.ThemeWin2000, false)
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

	syncTheme(api.ThemeMacOS, false)
	tt.Frame()
	if !tt.HasText("control=6 card=10.4") {
		t.Fatalf("macOS custom radii = %q, want control=6 card=10.4", tt.Texts())
	}
}

func TestThemeSettingPersistsAcrossTransports(t *testing.T) {
	for _, tr := range testTransports {
		t.Run(tr, func(t *testing.T) {
			env := startUIE2E(t, tr, store.Settings{
				DefaultSaveDir: t.TempDir(),
				Language:       "en",
				Theme:          string(api.ThemeMacOS),
				NightMode:      true,
			})
			if got := env.client.Settings().Theme; got != api.ThemeMacOS {
				t.Fatalf("%s 握手设置 Theme = %q, want macos", tr, got)
			}
			if !env.client.Settings().NightMode {
				t.Fatalf("%s 握手设置 NightMode = false, want true", tr)
			}
			snap := env.client.Settings()
			snap.Theme = api.ThemeWin2000
			snap.NightMode = false
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings(win2000 day): %v", err)
			}
			got := env.client.Settings()
			if got.Theme != api.ThemeWin2000 || got.NightMode {
				t.Fatalf("%s SaveSettings 后快照 = %+v, want win2000/day", tr, got)
			}
			snap.Theme = api.ThemeGlass
			snap.NightMode = true
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings(glass night): %v", err)
			}
			got = env.client.Settings()
			if got.Theme != api.ThemeGlass || !got.NightMode {
				t.Fatalf("%s SaveSettings 后快照 = %+v, want glass/night", tr, got)
			}
		})
	}
}
