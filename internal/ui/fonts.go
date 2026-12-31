// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// 手账主题的内嵌字体：霞鹜漫黑（LXGW Marker Gothic），马克笔手写风格，
// 覆盖简繁中文、日文、拉丁与西里尔字母（当前六种界面语言的文案均无缺字）。
// SIL OFL 1.1 授权，许可证全文见 assets/fonts/LXGWMarkerGothic-OFL.txt。
const journalFontFamily = "LXGW Marker Gothic"

//go:embed assets/fonts/LXGWMarkerGothic-Regular.ttf
var journalFontData []byte

// 字体随二进制内嵌且未修改，注册失败只可能是字体资源或平台文本引擎异常；
// 与图标资源一致，初始化期直接报错暴露问题。
func init() {
	if err := ui.RegisterFont(journalFontData, journalFontFamily); err != nil {
		panic("ui: register journal font: " + err.Error())
	}
}
