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

// themeModeSignal 镜像当前主题模式，驱动各窗口 SetTheme / SetThemes 与
// 控件局部样式（如 Win2000 方角、白色输入框）即时重绘。
var themeModeSignal = ui.NewSignal(string(api.ThemeModeSystem))

// 各主题实例缓存为包级指针：mygo 的 SetTheme 以指针相等判断主题是否变化，
// 固定指针可以避免无关的信号重算触发整窗重排。
var (
	defaultLightTheme = ui.LightTheme()
	defaultDarkTheme  = ui.DarkTheme()

	macOSLightTheme = buildMacOSLightTheme()
	macOSDarkTheme  = buildMacOSDarkTheme()
	win2000Theme    = buildWin2000Theme()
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

func buildWin2000Theme() *ui.Theme {
	t := *ui.LightTheme()
	t.Dark = false
	// 经典 3D 面板色（ButtonFace）与深蓝高亮色（Hilight）。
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
	// Win2000 标志性的淡黄色提示气泡。
	t.Inverse = s.Hex("#ffffe1")
	t.InverseText = s.Hex("#000000")
	t.Radius = 0
	t.Font = "Tahoma"
	t.FontSize = 12
	t.Spacing = 3.5
	return &t
}

// themeForMode 返回固定主题模式对应的 ui.Theme；ThemeModeSystem 返回 nil。
func themeForMode(mode api.ThemeMode) *ui.Theme {
	switch api.NormalizeThemeMode(string(mode)) {
	case api.ThemeModeLight:
		return defaultLightTheme
	case api.ThemeModeDark:
		return defaultDarkTheme
	case api.ThemeModeMacOSLight:
		return macOSLightTheme
	case api.ThemeModeMacOSDark:
		return macOSDarkTheme
	case api.ThemeModeWin2000:
		return win2000Theme
	default:
		return nil
	}
}

// themeSourceForMode 映射到 mygo 进程级外观源，让标题栏按钮、系统菜单和
// 原生对话框与所选主题的深浅色保持一致。
func themeSourceForMode(mode api.ThemeMode) mygo.ThemeSource {
	switch api.NormalizeThemeMode(string(mode)) {
	case api.ThemeModeDark, api.ThemeModeMacOSDark:
		return mygo.ThemeDark
	case api.ThemeModeSystem:
		return mygo.ThemeSystem
	default:
		return mygo.ThemeLight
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
func applyStartupThemeSource(mode string) {
	setAppThemeSource(themeSourceForMode(api.NormalizeThemeMode(mode)))
}

// syncThemeMode 同步主题信号与进程级外观源（标题栏 / 原生菜单 / 材质底色）。
func syncThemeMode(mode string) {
	m := api.NormalizeThemeMode(mode)
	if themeModeSignal.Peek() != string(m) {
		themeModeSignal.Set(string(m))
	}
	if appThemeSourceReady() {
		setAppThemeSource(themeSourceForMode(m))
	}
}

// applyThemeToContext 把主题应用到某个窗口的 ui.Context（窗口级，互不影响其它窗口）。
func applyThemeToContext(ctx *ui.Context, mode api.ThemeMode) {
	if mode == api.ThemeModeSystem {
		ctx.SetThemes(nil, nil)
		return
	}
	ctx.SetTheme(themeForMode(mode))
}

// windowThemeEffect 在当前窗口根视图挂载响应式主题。切换设置中的主题时
// 所有已打开窗口（含新建任务、详情子窗口）都会立即换肤。
func windowThemeEffect() {
	ctx := ui.Current()
	ui.Effect(func() {
		applyThemeToContext(ctx, api.NormalizeThemeMode(themeModeSignal.Get()))
	})
}

// themeControlRadius 为显式设置了 s.Radius 的自定义控件提供主题圆角
// （Win2000 一律为 0），必须在响应式上下文中调用。
func themeControlRadius(base float32) float32 {
	if api.NormalizeThemeMode(themeModeSignal.Get()) == api.ThemeModeWin2000 {
		return 0
	}
	return base
}

// themeCardRadius 调整自建卡片/行的圆角：Win2000 为直角，macOS 10.15 稍收敛。
func themeCardRadius(base float32) float32 {
	m := api.NormalizeThemeMode(themeModeSignal.Get())
	if m == api.ThemeModeWin2000 {
		return 0
	}
	if (m == api.ThemeModeMacOSLight || m == api.ThemeModeMacOSDark) && base > 8 {
		return base * 0.65
	}
	return base
}

// themeModeLabel 返回主题模式在当前界面语言下的下拉框显示标签。
func themeModeLabel(mode api.ThemeMode) string {
	switch api.NormalizeThemeMode(string(mode)) {
	case api.ThemeModeLight:
		return locales.SettingsThemeLight()
	case api.ThemeModeDark:
		return locales.SettingsThemeDark()
	case api.ThemeModeMacOSLight:
		return locales.SettingsThemeMacOSLight()
	case api.ThemeModeMacOSDark:
		return locales.SettingsThemeMacOSDark()
	case api.ThemeModeWin2000:
		return locales.SettingsThemeWin2000()
	default:
		return locales.SettingsThemeSystem()
	}
}

// themeModeOptions 生成下拉框选项列表与「标签 → 主题模式」映射。
func themeModeOptions() ([]string, map[string]api.ThemeMode) {
	modes := api.AllThemeModes()
	opts := make([]string, 0, len(modes))
	labelToMode := make(map[string]api.ThemeMode, len(modes))
	for _, m := range modes {
		lbl := themeModeLabel(m)
		opts = append(opts, lbl)
		labelToMode[lbl] = m
	}
	return opts, labelToMode
}

// previewThemesForMode 返回设置页主题预览卡片应展示的 ui.Theme 列表。
// 「跟随系统」并排展示日间与夜间两张预览，其余模式展示当前所选主题。
func previewThemesForMode(mode api.ThemeMode) []*ui.Theme {
	if api.NormalizeThemeMode(string(mode)) == api.ThemeModeSystem {
		return []*ui.Theme{defaultLightTheme, defaultDarkTheme}
	}
	if t := themeForMode(mode); t != nil {
		return []*ui.Theme{t}
	}
	return []*ui.Theme{defaultLightTheme}
}
