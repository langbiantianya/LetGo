// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// liquidGlassEnabled 报告是否开启了实验性的 Liquid Glass 效果。
func liquidGlassEnabled() bool { return GlobalSettings.LiquidGlass }

// liquidGlassBackdrop 是 Liquid Glass 开启时铺在窗口底层的柔和渐变。
// 玻璃材质采样的是同一窗口里先绘制的内容；没有这层底色，透视和边缘
// 折射都只会落在单调的窗口背景上，看不出玻璃效果。
func liquidGlassBackdrop() {
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		ui.GradientFill(ui.LinearGradient{
			Stops: []ui.GradientStop{
				{Color: s.Hex("#5b8def"), At: 0},
				{Color: s.Hex("#8b5cf6"), At: 0.5},
				{Color: s.Hex("#ec4899"), At: 1},
			},
			Angle: 135,
		}),
	).IgnoreInput(true)
}

// liquidGlassWindow 在开启 Liquid Glass 时给独立窗口套上渐变底色与玻璃
// 面板；关闭时原样渲染 content。
func liquidGlassWindow(content func()) {
	if !liquidGlassEnabled() {
		content()
		return
	}
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		liquidGlassBackdrop()
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8))).Children(func() {
			ui.Column().
				Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(16), s.Overflow(s.Clip))).
				Material(glass.Glass{}).
				Children(content)
		})
	})
}
