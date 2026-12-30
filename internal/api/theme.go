// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package api

import "strings"

// Theme 标识 mygo 原生界面的主题样式；每个主题配合 Settings.NightMode
// 拥有日间与夜间两套配色，由独立的日夜模式按钮切换。
type Theme string

const (
	// ThemeDefault 默认主题（沿用 mygo 原生日/夜配色）。
	ThemeDefault Theme = "default"
	// ThemeMacOS macOS 10.15（Catalina）风格主题。
	ThemeMacOS Theme = "macos"
	// ThemeWin2000 Windows 2000 经典样式主题。
	ThemeWin2000 Theme = "win2000"
	// ThemeGlass Liquid Glass 玻璃主题。
	ThemeGlass Theme = "glass"
	// ThemeGTK GTK（Adwaita 风格）主题。
	ThemeGTK Theme = "gtk"
	// ThemeKDE KDE（Breeze 风格）主题。
	ThemeKDE Theme = "kde"
)

// AllThemes 返回设置页与配置工具展示用的有序主题列表。
func AllThemes() []Theme {
	return []Theme{ThemeDefault, ThemeMacOS, ThemeWin2000, ThemeGlass, ThemeGTK, ThemeKDE}
}

// ThemeStrings 返回全部合法主题的字符串形式，供 enumField 等使用。
func ThemeStrings() []string {
	themes := AllThemes()
	out := make([]string, 0, len(themes))
	for _, t := range themes {
		out = append(out, string(t))
	}
	return out
}

// NormalizeTheme 把设置值归一到受支持的主题；空值或未知值回落到默认主题。
func NormalizeTheme(v string) Theme {
	switch Theme(strings.ToLower(strings.TrimSpace(v))) {
	case ThemeMacOS:
		return ThemeMacOS
	case ThemeWin2000:
		return ThemeWin2000
	case ThemeGlass:
		return ThemeGlass
	case ThemeGTK:
		return ThemeGTK
	case ThemeKDE:
		return ThemeKDE
	default:
		return ThemeDefault
	}
}
