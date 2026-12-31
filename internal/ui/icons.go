// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 默认主题图标资源来自 Lucide（ISC 许可），原样取自 lucide-static v1.89.0，
// 每个文件顶部保留 @license 注释；手账主题使用 assets/icons/journal 下原创的
// 手绘风格 SVG（随项目按 MPL-2.0 分发）。
//
// 为什么不是 "自造"：mygo 没有跨平台内置图标集——plugins/sfsymbols 只在
// macOS 由系统绘制，其它平台只有虚线方块占位。官方文档给的做法就是用
// Lucide / Heroicons / Tabler / Material Symbols 这类现成 SVG，交给
// ui.Icon 按文字颜色着色。所以这里的角色是"把图标集的资产搬进来"，
// 不是画图标。手账主题的手绘图标则是对同一套语义的原创草图变体。
//
//go:embed assets/icons/*.svg
var iconFiles embed.FS

//go:embed assets/icons/journal/*.svg
var journalIconFiles embed.FS

// mustIcon 解析一个默认主题图标。
//
// 解析只做一次（在包初始化期），ui.MustParseSVG 的代价不进入任何视图函数。
func mustIcon(name string) *ui.SVG {
	data, err := iconFiles.ReadFile("assets/icons/" + name + ".svg")
	if err != nil {
		// 资源随二进制打包：读不到只可能是 embed 指令写错了，属于构建期错误。
		panic("ui: missing icon asset " + name + ": " + err.Error())
	}
	return ui.MustParseSVG(data)
}

// mustJournalIcon 解析一个手账主题手绘图标。
func mustJournalIcon(name string) *ui.SVG {
	data, err := journalIconFiles.ReadFile("assets/icons/journal/" + name + ".svg")
	if err != nil {
		panic("ui: missing journal icon asset " + name + ": " + err.Error())
	}
	return ui.MustParseSVG(data)
}

// themeIcon 保存一个图标在默认主题与手账主题下的两种画法，通过 get 交给
// ui.Icon(func() *ui.SVG)；切主题时图标随信号响应式替换。
type themeIcon struct {
	normal  *ui.SVG
	journal *ui.SVG
}

func (i themeIcon) get() *ui.SVG {
	if journalThemeActive() {
		return i.journal
	}
	return i.normal
}

func newThemeIcon(name string) themeIcon {
	return themeIcon{normal: mustIcon(name), journal: mustJournalIcon(name)}
}

var (
	iconPlay     = newThemeIcon("play")
	iconPause    = newThemeIcon("pause")
	iconTrash    = newThemeIcon("trash-2")
	iconInfo     = newThemeIcon("info")
	iconFolder   = newThemeIcon("folder")
	iconFile     = newThemeIcon("file")
	iconDownload = newThemeIcon("download")
	iconReplay   = newThemeIcon("rotate-ccw")
	iconPlus     = newThemeIcon("plus")
	iconSettings = newThemeIcon("settings")
	iconBack     = newThemeIcon("arrow-left")
	iconClose    = newThemeIcon("x")
	iconSearch   = newThemeIcon("search")
)

// iconButton 是 ui.Button 的官方"纯图标按钮"写法：
// 空标签 + Children 里放 ui.Icon + 必须给 Label/Tooltip 供辅助技术。
// 这里只是把那四行收成一个助手，没有替换任何原生组件；手账主题下再给
// 按钮一点随机的歪斜，看起来像手贴在页面上。
func iconButton(icon themeIcon, label, tooltip string, onClick func()) ui.Element {
	b := glassButton("").Label(label).Tooltip(tooltip).OnClick(onClick)
	// 手账主题里图标按钮都像画在纸上：去掉默认按钮的纸片底与描边，
	// 只保留悬停时的柔和晕染；工具栏之外（设置返回、行内操作）也一致。
	b = journalWhenActive(b,
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Padding(s.Pad(6, 10)),
	)
	b.Children(func() {
		ui.Icon(icon.get).Style(s.Width(16), s.Height(16))
	})
	return journalTiltByText(b, "icon:"+label, 3.0, 2.0)
}
