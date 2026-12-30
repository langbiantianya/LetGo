// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain a copy at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/internal/rpc"
	"letgo/locales"
)

// RunDemo 是浏览器（wasm）演示入口：与 RunChild 相同的建窗与生命周期
// 流程，但客户端由调用方注入（演示用内存 mock），不读环境变量、不拨号。
func RunDemo(c rpc.Client) int {
	applyHandshakeLanguage(c)
	applyStartupThemeSource(c.Settings().Theme, c.Settings().ColorScheme)

	m := NewMainWindow(c)

	onMain := func(fn func()) { mygo.App.WhenReady(fn) }
	c.SetOnShow(func() { onMain(m.ShowFromTray) })
	c.SetOnShowAddTask(func(p api.ShowAddTaskParams) {
		onMain(func() {
			m.ShowFromTray()
			ShowAddTaskDialogForURL(c, p)
		})
	})
	c.SetOnShowSettings(func() { onMain(m.ShowSettingsFromTray) })
	c.SetOnLanguage(func() { onMain(m.applyLanguage) })

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     locales.MainWindowTitle(),
			Width:     1100,
			Height:    720,
			MinWidth:  760,
			MinHeight: 480,
			Content:   ui.View(m.view),
		})
		m.attach(win)
		win.Show()
	})

	err := mygo.App.Run()
	m.Close()
	_ = c.Close()
	if err != nil {
		return 1
	}
	return 0
}
