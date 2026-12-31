// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/locales"
)

// 主题样式（默认 / macOS Catalina / Windows 2000 / 玻璃 / GTK / KDE / 手账）与日夜模式
// （日间 / 夜间 / 跟随系统）各自有独立信号，共同决定当前应用的主题：每个
// 样式都有日、夜两套配色，由设置页独立的三段滑块切换，选「跟随系统」时由
// 系统外观在所选样式的日/夜两套之间自动选择。玻璃（Liquid Glass）是主题
// 之一，不再是独立开关。
var (
	themeStyleSignal       = ui.NewSignal(string(api.ThemeDefault))
	themeSchemeSignal      = ui.NewSignal(string(api.ColorSchemeSystem))
	reduceAnimationsSignal = ui.NewSignal(false)
)

// 每个主题样式 × 日夜两套的基础配色（尚未套用系统强调色等桌面偏好）。
// 以包级指针缓存，避免无谓重建；最终展示的 *ui.Theme 会经 WithPreferences
// 派生，取得与 mygo「跟随系统」默认主题一致的桌面强调色。
var (
	defaultLightTheme = ui.LightTheme()
	defaultDarkTheme  = ui.DarkTheme()

	macOSLightTheme = buildMacOSLightTheme()
	macOSDarkTheme  = buildMacOSDarkTheme()

	win2000DayTheme   = buildWin2000DayTheme()
	win2000NightTheme = buildWin2000NightTheme()

	glassDayTheme   = buildGlassDayTheme()
	glassNightTheme = buildGlassNightTheme()

	gtkDayTheme   = buildGTKDayTheme()
	gtkNightTheme = buildGTKNightTheme()

	kdeDayTheme   = buildKDEDayTheme()
	kdeNightTheme = buildKDENightTheme()

	journalDayTheme   = buildJournalDayTheme()
	journalNightTheme = buildJournalNightTheme()
)

func buildMacOSLightTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Dark = false
	t.Background = s.Hex("#ececec")
	t.Surface = s.Hex("#ffffff")
	t.SurfaceHover = s.Hex("#f3f3f6")
	t.SurfacePressed = s.Hex("#e5e5ea")
	t.Border = s.Hex("#d1d1d6")
	t.BorderStrong = s.Hex("#b4b4bb")
	t.Text = s.Hex("#1d1d1f")
	t.TextMuted = s.Hex("#6e6e73")
	t.Accent = s.Hex("#007aff")
	t.AccentHover = s.Hex("#1a86ff")
	t.AccentPressed = s.Hex("#0063cc")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#a6a6ab")
	t.Danger = s.Hex("#e0342b")
	t.Warning = s.Hex("#d97a00")
	t.Success = s.Hex("#1fa33b")
	t.Selection = s.RGBA(0, 122, 255, 0.18)
	t.Focus = s.RGBA(0, 122, 255, 0.5)
	t.Scrollbar = s.RGBA(0, 0, 0, 0.3)
	t.Radius = 6
	t.FontSize = 13
	t.Spacing = 4
	t.FocusRingWidth = 3
	t.FocusRingOffset = 1
	return &t
}

func buildMacOSDarkTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Dark = true
	t.Background = s.Hex("#1e1e1e")
	t.Surface = s.Hex("#2d2d2d")
	t.SurfaceHover = s.Hex("#383838")
	t.SurfacePressed = s.Hex("#434343")
	t.Border = s.Hex("#484848")
	t.BorderStrong = s.Hex("#606060")
	t.Text = s.Hex("#f2f2f7")
	t.TextMuted = s.Hex("#98989d")
	t.Accent = s.Hex("#0a84ff")
	t.AccentHover = s.Hex("#3398ff")
	t.AccentPressed = s.Hex("#0070e8")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#66666b")
	t.Danger = s.Hex("#ff453a")
	t.Warning = s.Hex("#ff9f0a")
	t.Success = s.Hex("#30d158")
	t.Selection = s.RGBA(10, 132, 255, 0.32)
	t.Focus = s.RGBA(10, 132, 255, 0.6)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.28)
	t.Radius = 6
	t.FontSize = 13
	t.Spacing = 4
	t.FocusRingWidth = 3
	t.FocusRingOffset = 1
	return &t
}

// buildWin2000DayTheme 是 Windows 2000 经典日间外观：3D 面板银灰底、
// 深海军蓝高亮、Tahoma 12pt、全直角、方形经典滚动条与淡黄提示气泡。
func buildWin2000DayTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Dark = false
	t.Background = s.Hex("#d4d0c8")
	t.Surface = s.Hex("#d4d0c8")
	t.SurfaceHover = s.Hex("#dedbd4")
	t.SurfacePressed = s.Hex("#c4bfb5")
	t.Border = s.Hex("#808080")
	t.BorderStrong = s.Hex("#3f3d3a")
	t.Text = s.Hex("#000000")
	t.TextMuted = s.Hex("#4a4845")
	t.Accent = s.Hex("#0a246a")
	t.AccentHover = s.Hex("#183a8a")
	t.AccentPressed = s.Hex("#061742")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#6a6a68")
	t.Danger = s.Hex("#8b0000")
	t.Warning = s.Hex("#7a5c00")
	t.Success = s.Hex("#006400")
	t.Selection = s.RGBA(10, 36, 106, 0.2)
	t.Focus = s.RGBA(10, 36, 106, 0.7)
	t.FocusRingWidth = 1
	t.FocusRingOffset = 0
	t.Scrollbar = s.RGBA(176, 172, 164, 1)
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 16, ThumbWidth: 14, Square: true, Flush: true,
	}
	t.Inverse = s.Hex("#ffffe1")
	t.InverseText = s.Hex("#000000")
	t.Radius = 0
	t.Font = "Tahoma"
	t.FontSize = 12
	t.Spacing = 3.5
	return &t
}

// buildWin2000NightTheme 是 Windows 2000 主题的夜间外观：保留直角、Tahoma
// 12pt、方形滚动条与淡黄提示气泡等经典特征，面板与文字转为深色。
func buildWin2000NightTheme() *ui.Theme {
	t := *buildWin2000DayTheme()
	t.Dark = true
	t.Background = s.Hex("#252525")
	t.Surface = s.Hex("#3c3c3c")
	t.SurfaceHover = s.Hex("#484848")
	t.SurfacePressed = s.Hex("#2f2f2f")
	t.Border = s.Hex("#7a7a7a")
	t.BorderStrong = s.Hex("#b0b0b0")
	t.Text = s.Hex("#f0f0f0")
	t.TextMuted = s.Hex("#b8b8b8")
	t.Accent = s.Hex("#0a246a")
	t.AccentHover = s.Hex("#1e46a8")
	t.AccentPressed = s.Hex("#061742")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#8a8a8a")
	t.Danger = s.Hex("#e05252")
	t.Warning = s.Hex("#d9a441")
	t.Success = s.Hex("#4ea72e")
	t.Selection = s.RGBA(90, 130, 215, 0.45)
	t.Focus = s.RGBA(170, 195, 255, 0.7)
	t.Scrollbar = s.RGBA(150, 150, 150, 1)
	return &t
}

func buildGlassDayTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Dark = false
	t.Background = s.Hex("#e9eef7")
	t.Surface = s.Hex("#f7f9fc")
	t.SurfaceHover = s.Hex("#eef2f9")
	t.SurfacePressed = s.Hex("#e0e7f2")
	t.Border = s.Hex("#cfd7e3")
	t.BorderStrong = s.Hex("#aab6c8")
	t.Text = s.Hex("#161b24")
	t.TextMuted = s.Hex("#5b6678")
	t.Accent = s.Hex("#2563eb")
	t.AccentHover = s.Hex("#1d4ed8")
	t.AccentPressed = s.Hex("#1e40af")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#7c8799")
	t.Danger = s.Hex("#dc2626")
	t.Warning = s.Hex("#d97706")
	t.Success = s.Hex("#16a34a")
	t.Selection = s.RGBA(37, 99, 235, 0.22)
	t.Focus = s.RGBA(37, 99, 235, 0.55)
	t.Scrollbar = s.RGBA(0, 0, 0, 0.26)
	t.Radius = 10
	t.Spacing = 4
	return &t
}

func buildGlassNightTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Dark = true
	t.Background = s.Hex("#12151c")
	t.Surface = s.Hex("#1d222c")
	t.SurfaceHover = s.Hex("#272e3a")
	t.SurfacePressed = s.Hex("#323b4a")
	t.Border = s.Hex("#394353")
	t.BorderStrong = s.Hex("#556175")
	t.Text = s.Hex("#f3f5f9")
	t.TextMuted = s.Hex("#9aa6b8")
	t.Accent = s.Hex("#3b82f6")
	t.AccentHover = s.Hex("#60a5fa")
	t.AccentPressed = s.Hex("#2563eb")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#6c7788")
	t.Danger = s.Hex("#ef4444")
	t.Warning = s.Hex("#f59e0b")
	t.Success = s.Hex("#22c55e")
	t.Selection = s.RGBA(59, 130, 246, 0.36)
	t.Focus = s.RGBA(96, 165, 250, 0.6)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.3)
	t.Radius = 10
	t.Spacing = 4
	return &t
}

// buildGTKDayTheme 是 GTK（Adwaita 亮色）风格主题：浅灰窗口底、近白控件面、
// 柔和圆角与 GNOME 蓝作为系统未提供强调色时的兜底。
func buildGTKDayTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Dark = false
	t.Background = s.Hex("#fafafa")
	t.Surface = s.Hex("#ffffff")
	t.SurfaceHover = s.Hex("#f0f0f0")
	t.SurfacePressed = s.Hex("#e2e2e2")
	t.Border = s.Hex("#cdc7c2")
	t.BorderStrong = s.Hex("#a8a29e")
	t.Text = s.Hex("#241f31")
	t.TextMuted = s.Hex("#5e5c64")
	t.Accent = s.Hex("#3584e4")
	t.AccentHover = s.Hex("#4a90e8")
	t.AccentPressed = s.Hex("#1c71d8")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#9a9996")
	t.Danger = s.Hex("#c01c28")
	t.Warning = s.Hex("#9c6e03")
	t.Success = s.Hex("#1b855e")
	t.Selection = s.RGBA(53, 132, 228, 0.25)
	t.Focus = s.RGBA(53, 132, 228, 0.55)
	t.Scrollbar = s.RGBA(0, 0, 0, 0.28)
	t.Radius = 6
	t.FontSize = 13
	t.Spacing = 4
	return &t
}

func buildGTKNightTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Dark = true
	t.Background = s.Hex("#242424")
	t.Surface = s.Hex("#303030")
	t.SurfaceHover = s.Hex("#3a3a3a")
	t.SurfacePressed = s.Hex("#454545")
	t.Border = s.Hex("#4a4a4a")
	t.BorderStrong = s.Hex("#6a6a6a")
	t.Text = s.Hex("#ffffff")
	t.TextMuted = s.Hex("#a8a8a8")
	t.Accent = s.Hex("#3584e4")
	t.AccentHover = s.Hex("#62a0ea")
	t.AccentPressed = s.Hex("#1c71d8")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#77767b")
	t.Danger = s.Hex("#ff7b63")
	t.Warning = s.Hex("#f8e45c")
	t.Success = s.Hex("#8ff0a4")
	t.Selection = s.RGBA(53, 132, 228, 0.35)
	t.Focus = s.RGBA(98, 160, 234, 0.6)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.25)
	t.Radius = 6
	t.FontSize = 13
	t.Spacing = 4
	return &t
}

// buildKDEDayTheme 是 KDE（Breeze 亮色）风格主题：轻灰窗口底、更克制的
// 4px 圆角与 Breeze 蓝作为系统未提供强调色时的兜底。
func buildKDEDayTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Dark = false
	t.Background = s.Hex("#eff0f1")
	t.Surface = s.Hex("#fcfcfc")
	t.SurfaceHover = s.Hex("#e7e8e9")
	t.SurfacePressed = s.Hex("#d8dadb")
	t.Border = s.Hex("#bdc3c7")
	t.BorderStrong = s.Hex("#95a2a8")
	t.Text = s.Hex("#232627")
	t.TextMuted = s.Hex("#6c7378")
	t.Accent = s.Hex("#3daee9")
	t.AccentHover = s.Hex("#2b9cd8")
	t.AccentPressed = s.Hex("#1e86bf")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#7f8c8d")
	t.Danger = s.Hex("#da4453")
	t.Warning = s.Hex("#c97a00")
	t.Success = s.Hex("#27ae60")
	t.Selection = s.RGBA(61, 174, 233, 0.25)
	t.Focus = s.RGBA(61, 174, 233, 0.55)
	t.Scrollbar = s.RGBA(0, 0, 0, 0.3)
	t.Radius = 4
	t.FontSize = 13
	t.Spacing = 4
	return &t
}

func buildKDENightTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Dark = true
	t.Background = s.Hex("#232629")
	t.Surface = s.Hex("#31363b")
	t.SurfaceHover = s.Hex("#3b4045")
	t.SurfacePressed = s.Hex("#4d5156")
	t.Border = s.Hex("#4d5156")
	t.BorderStrong = s.Hex("#7a8287")
	t.Text = s.Hex("#eff0f1")
	t.TextMuted = s.Hex("#a1a5a8")
	t.Accent = s.Hex("#3daee9")
	t.AccentHover = s.Hex("#62c0ef")
	t.AccentPressed = s.Hex("#2b9cd8")
	t.AccentText = s.Hex("#ffffff")
	t.InactiveAccent = s.Hex("#7f8c8d")
	t.Danger = s.Hex("#da4453")
	t.Warning = s.Hex("#f67400")
	t.Success = s.Hex("#27ae60")
	t.Selection = s.RGBA(61, 174, 233, 0.35)
	t.Focus = s.RGBA(61, 174, 233, 0.6)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.3)
	t.Radius = 4
	t.FontSize = 13
	t.Spacing = 4
	return &t
}

// buildJournalDayTheme 是手账（手绘纸质）主题的日间外观：暖米色纸面、
// 棕褐色墨水字、陶土红印章式强调色、淡黄荧光笔选区与内嵌的霞鹜漫黑
// 手写字体，圆角略放大模拟剪贴簿卡片。
func buildJournalDayTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Dark = false
	t.Background = s.Hex("#f3ead7")
	t.Surface = s.Hex("#fbf6ea")
	t.SurfaceHover = s.Hex("#f2e8d4")
	t.SurfacePressed = s.Hex("#e8dac0")
	t.Border = s.Hex("#d5c5a8")
	t.BorderStrong = s.Hex("#b3a082")
	t.Text = s.Hex("#3f3528")
	t.TextMuted = s.Hex("#857766")
	t.Accent = s.Hex("#c96545")
	t.AccentHover = s.Hex("#d87856")
	t.AccentPressed = s.Hex("#b35539")
	t.AccentText = s.Hex("#fff9ee")
	t.InactiveAccent = s.Hex("#b0a18b")
	t.Danger = s.Hex("#c44a3b")
	t.Warning = s.Hex("#b9842a")
	t.Success = s.Hex("#648c55")
	t.Selection = s.RGBA(255, 214, 102, 0.55)
	t.Focus = s.RGBA(201, 101, 69, 0.55)
	t.Scrollbar = s.RGBA(96, 78, 56, 0.32)
	t.Inverse = s.Hex("#4a3a2c")
	t.InverseText = s.Hex("#fff9ee")
	t.Radius = 8
	t.Font = journalFontFamily
	t.FontSize = 14
	t.Spacing = 4
	return &t
}

// buildJournalNightTheme 是手账主题的夜间外观：深棕墨色纸面配米白字，
// 保留手写字体、暖珊瑚强调色与琥珀色选区高亮。
func buildJournalNightTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Dark = true
	t.Background = s.Hex("#1f1a15")
	t.Surface = s.Hex("#2a231c")
	t.SurfaceHover = s.Hex("#352c23")
	t.SurfacePressed = s.Hex("#41362a")
	t.Border = s.Hex("#4d4032")
	t.BorderStrong = s.Hex("#7a6650")
	t.Text = s.Hex("#f0e6d3")
	t.TextMuted = s.Hex("#a89880")
	t.Accent = s.Hex("#d97c58")
	t.AccentHover = s.Hex("#e89372")
	t.AccentPressed = s.Hex("#bf6543")
	t.AccentText = s.Hex("#241b13")
	t.InactiveAccent = s.Hex("#7d6e5b")
	t.Danger = s.Hex("#e06b5a")
	t.Warning = s.Hex("#d9a441")
	t.Success = s.Hex("#8fb87a")
	t.Selection = s.RGBA(255, 196, 107, 0.32)
	t.Focus = s.RGBA(217, 124, 88, 0.65)
	t.Scrollbar = s.RGBA(240, 230, 211, 0.28)
	t.Inverse = s.Hex("#f3e8d5")
	t.InverseText = s.Hex("#241b13")
	t.Radius = 8
	t.Font = journalFontFamily
	t.FontSize = 14
	t.Spacing = 4
	return &t
}

// baseThemeFor 返回主题样式在日/夜模式下的基础配色（尚未套桌面偏好）。
func baseThemeFor(theme api.Theme, night bool) *ui.Theme {
	switch api.NormalizeTheme(string(theme)) {
	case api.ThemeMacOS:
		if night {
			return macOSDarkTheme
		}
		return macOSLightTheme
	case api.ThemeWin2000:
		if night {
			return win2000NightTheme
		}
		return win2000DayTheme
	case api.ThemeGlass:
		if night {
			return glassNightTheme
		}
		return glassDayTheme
	case api.ThemeGTK:
		if night {
			return gtkNightTheme
		}
		return gtkDayTheme
	case api.ThemeKDE:
		if night {
			return kdeNightTheme
		}
		return kdeDayTheme
	case api.ThemeJournal:
		if night {
			return journalNightTheme
		}
		return journalDayTheme
	default:
		if night {
			return defaultDarkTheme
		}
		return defaultLightTheme
	}
}

// themeSourceFor 映射到 mygo 进程级外观源（标题栏按钮、原生菜单与对话框
// 的深浅色），跟随当前日夜模式；跟随系统时交给 mygo 自己跟随系统。
func themeSourceFor(theme api.Theme, scheme api.ColorScheme) mygo.ThemeSource {
	switch api.NormalizeColorScheme(string(scheme)) {
	case api.ColorSchemeLight:
		return mygo.ThemeLight
	case api.ColorSchemeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// setAppThemeSource 是 mygo.Theme.SetSource 的间接层。mygo 的 SetSource 经
// onMain 跨线程投递并在非主线程上阻塞等待；无头测试没有运行中的事件循环，
// 所以只在应用已就绪时才下发（测试里可替换此变量观察）。
var setAppThemeSource = mygo.Theme.SetSource

// appThemeSourceReady 判断 mygo 事件循环是否已运行；测试里可替换。
var appThemeSourceReady = mygo.App.IsReady

// applyStartupThemeSource 在 App.Run() 之前（真实进程主线程上）把已保存的
// 主题外观源交给 mygo，让首帧窗口外观与主题一致。
func applyStartupThemeSource(theme api.Theme, scheme api.ColorScheme) {
	setAppThemeSource(themeSourceFor(api.NormalizeTheme(string(theme)), scheme))
}

// syncTheme 同步主题样式/日夜信号与进程级外观源，供设置修改、握手与重连调用。
func syncTheme(theme api.Theme, scheme api.ColorScheme) {
	t := api.NormalizeTheme(string(theme))
	sc := api.NormalizeColorScheme(string(scheme))
	if themeStyleSignal.Peek() != string(t) {
		themeStyleSignal.Set(string(t))
	}
	if themeSchemeSignal.Peek() != string(sc) {
		themeSchemeSignal.Set(string(sc))
	}
	if appThemeSourceReady() {
		setAppThemeSource(themeSourceFor(t, sc))
	}
	syncReduceAnimations(GlobalSettings.ReduceAnimations)
}

// syncReduceAnimations 把手账等动态背景主题的「减弱动画效果」设置同步到
// 界面信号，供背景绘制与设置页响应式读取。
func syncReduceAnimations(on bool) {
	if reduceAnimationsSignal.Peek() != on {
		reduceAnimationsSignal.Set(on)
	}
}

// windowThemeEffect 在当前窗口根视图挂载响应式主题：主题样式、日夜模式或
// 系统强调色等桌面偏好变化时，所有已打开窗口（含新建任务、详情子窗口）立即换肤。
//
// 日间/夜间固定使用对应一套配色；跟随系统时用 SetThemes 把所选样式的
// 日/夜两套交给 mygo，由系统外观决定并响应系统切换。
func windowThemeEffect() {
	ctx := ui.Current()
	ui.Effect(func() {
		style := api.NormalizeTheme(themeStyleSignal.Get())
		scheme := api.NormalizeColorScheme(themeSchemeSignal.Get())
		prefs := ctx.Preferences()
		light := baseThemeFor(style, false).WithPreferences(prefs)
		dark := baseThemeFor(style, true).WithPreferences(prefs)
		switch scheme {
		case api.ColorSchemeLight:
			ctx.SetTheme(light)
		case api.ColorSchemeDark:
			ctx.SetTheme(dark)
		default:
			ctx.SetThemes(light, dark)
		}
	})
}

// currentThemeStyle 返回当前主题样式（非响应式快照）。
func currentThemeStyle() api.Theme {
	return api.NormalizeTheme(themeStyleSignal.Peek())
}

// glassThemeActive 报告当前是否处于玻璃主题（玻璃已是独立主题，不再是开关）。
// 在响应式上下文中调用会订阅主题样式与日夜模式信号。
func glassThemeActive() bool {
	return api.NormalizeTheme(themeStyleSignal.Get()) == api.ThemeGlass
}

func glassThemeActivePeek() bool {
	return currentThemeStyle() == api.ThemeGlass
}

// themeControlRadius 为显式设置了 s.Radius 的自定义控件提供主题圆角
// （Win2000 一律为 0），必须在响应式上下文中调用。
func themeControlRadius(base float32) float32 {
	if api.NormalizeTheme(themeStyleSignal.Get()) == api.ThemeWin2000 {
		return 0
	}
	return base
}

// themeCardRadius 调整自建卡片/行的圆角：Win2000 为直角，macOS Catalina 稍收敛。
func themeCardRadius(base float32) float32 {
	m := api.NormalizeTheme(themeStyleSignal.Get())
	if m == api.ThemeWin2000 {
		return 0
	}
	if m == api.ThemeMacOS && base > 8 {
		return base * 0.65
	}
	return base
}

// themeLabel 返回主题样式在当前界面语言下的显示标签。
func themeLabel(theme api.Theme) string {
	switch api.NormalizeTheme(string(theme)) {
	case api.ThemeMacOS:
		return locales.SettingsThemeMacOS()
	case api.ThemeWin2000:
		return locales.SettingsThemeWin2000()
	case api.ThemeGlass:
		return locales.SettingsThemeGlass()
	case api.ThemeGTK:
		return locales.SettingsThemeGTK()
	case api.ThemeKDE:
		return locales.SettingsThemeKDE()
	case api.ThemeJournal:
		return locales.SettingsThemeJournal()
	default:
		return locales.SettingsThemeDefault()
	}
}

// themeOptions 生成主题下拉框选项列表与「标签 → 主题」映射。
func themeOptions() ([]string, map[string]api.Theme) {
	themes := api.AllThemes()
	opts := make([]string, 0, len(themes))
	labelToTheme := make(map[string]api.Theme, len(themes))
	for _, t := range themes {
		lbl := themeLabel(t)
		opts = append(opts, lbl)
		labelToTheme[lbl] = t
	}
	return opts, labelToTheme
}
