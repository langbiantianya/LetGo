// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package api

import "strings"

// Theme 标识 mygo 原生界面的主题样式；每个主题配合 Settings.ColorScheme
// 拥有日间与夜间两套配色，由独立的日夜模式滑块切换（也可跟随系统）。
type Theme string

const (
	// ThemeDefault 默认主题（沿用 mygo 原生日/夜配色）。
	ThemeDefault Theme = "default"
	// ThemeMacOS macOS Catalina 风格主题。
	ThemeMacOS Theme = "macos"
	// ThemeWin2000 Windows 2000 经典样式主题。
	ThemeWin2000 Theme = "win2000"
	// ThemeGlass Liquid Glass 玻璃主题。
	ThemeGlass Theme = "glass"
	// ThemeGTK GTK（Adwaita 风格）主题。
	ThemeGTK Theme = "gtk"
	// ThemeKDE KDE（Breeze 风格）主题。
	ThemeKDE Theme = "kde"
	// ThemeJournal 手账（手绘纸质风格）主题。
	ThemeJournal Theme = "journal"
)

// AllThemes 返回设置页与配置工具展示用的有序主题列表。
func AllThemes() []Theme {
	return []Theme{ThemeDefault, ThemeMacOS, ThemeWin2000, ThemeGlass, ThemeGTK, ThemeKDE, ThemeJournal}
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

// ThemeHasDynamicBackground 报告该主题是否带有会持续播放的动态背景动画。
// 目前只有手账主题的格子页涂鸦会循环播放；设置页据此决定是否显示
// 「减弱动画效果」开关。
func ThemeHasDynamicBackground(t Theme) bool {
	return NormalizeTheme(string(t)) == ThemeJournal
}

// ColorScheme 是主题的日/夜模式：日间、夜间或跟随系统。
type ColorScheme string

const (
	// ColorSchemeSystem 跟随系统浅/深色外观。
	ColorSchemeSystem ColorScheme = "system"
	// ColorSchemeLight 固定日间外观。
	ColorSchemeLight ColorScheme = "light"
	// ColorSchemeDark 固定夜间外观。
	ColorSchemeDark ColorScheme = "dark"
)

// AllColorSchemes 返回日夜模式滑块（日间 / 夜间 / 跟随系统）的顺序。
func AllColorSchemes() []ColorScheme {
	return []ColorScheme{ColorSchemeLight, ColorSchemeDark, ColorSchemeSystem}
}

// ColorSchemeStrings 返回全部合法日夜模式的字符串形式，供 enumField 等使用。
func ColorSchemeStrings() []string {
	schemes := AllColorSchemes()
	out := make([]string, 0, len(schemes))
	for _, sc := range schemes {
		out = append(out, string(sc))
	}
	return out
}

// NormalizeColorScheme 把设置值归一到受支持的日夜模式；空值或未知值回落到跟随系统。
func NormalizeColorScheme(v string) ColorScheme {
	switch ColorScheme(strings.ToLower(strings.TrimSpace(v))) {
	case ColorSchemeLight:
		return ColorSchemeLight
	case ColorSchemeDark:
		return ColorSchemeDark
	default:
		return ColorSchemeSystem
	}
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
	case ThemeJournal:
		return ThemeJournal
	default:
		return ThemeDefault
	}
}
