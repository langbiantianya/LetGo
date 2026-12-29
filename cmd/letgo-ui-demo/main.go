// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain a copy at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// letgo-ui-demo 把 LetGo 的 mygoui 界面编译为 wasm 在浏览器里运行，
// 数据来自 internal/uidemo 的内存 mock——落地页「在线试用」的产物入口。
package main

import (
	"os"
	"runtime/debug"

	"letgo/internal/ui"
	"letgo/internal/uidemo"
)

func main() {
	debug.SetGCPercent(80)
	os.Exit(ui.RunDemo(uidemo.New()))
}
