// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package api

import "strings"

// ThemeMode 标识 mygo 原生界面的外观主题。
type ThemeMode string

const (
	// ThemeModeSystem 跟随系统浅/深色，使用默认日间/夜间配色。
	ThemeModeSystem ThemeMode = "system"
	// ThemeModeLight 固定默认日间模式。
	ThemeModeLight ThemeMode = "light"
	// ThemeModeDark 固定默认夜间模式。
	ThemeModeDark ThemeMode = "dark"
	// ThemeModeMacOSLight macOS 10.15（Catalina）风格日间模式。
	ThemeModeMacOSLight ThemeMode = "macos-light"
	// ThemeModeMacOSDark macOS 10.15（Catalina）风格夜间模式。
	ThemeModeMacOSDark ThemeMode = "macos-dark"
	// ThemeModeWin2000 Windows 2000 经典界面样式（固定浅色的银色配色）。
	ThemeModeWin2000 ThemeMode = "win2000"
)

// AllThemeModes 返回设置页与配置工具展示用的有序主题列表。
func AllThemeModes() []ThemeMode {
	return []ThemeMode{
		ThemeModeSystem,
		ThemeModeLight,
		ThemeModeDark,
		ThemeModeMacOSLight,
		ThemeModeMacOSDark,
		ThemeModeWin2000,
	}
}

// ThemeModeStrings 返回全部合法主题的字符串形式，供 enumField 等使用。
func ThemeModeStrings() []string {
	modes := AllThemeModes()
	out := make([]string, 0, len(modes))
	for _, m := range modes {
		out = append(out, string(m))
	}
	return out
}

// NormalizeThemeMode 把设置值归一到受支持的主题；空值或未知值回落到跟随系统。
func NormalizeThemeMode(v string) ThemeMode {
	switch ThemeMode(strings.ToLower(strings.TrimSpace(v))) {
	case ThemeModeLight:
		return ThemeModeLight
	case ThemeModeDark:
		return ThemeModeDark
	case ThemeModeMacOSLight:
		return ThemeModeMacOSLight
	case ThemeModeMacOSDark:
		return ThemeModeMacOSDark
	case ThemeModeWin2000:
		return ThemeModeWin2000
	default:
		return ThemeModeSystem
	}
}
