// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain a copy at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

//go:build js

package diskstat

import "errors"

// platformUsage 在浏览器（js/wasm）里没有真实文件系统，返回不支持错误；
// wasm 演示入口用 mock 数据顶替磁盘占用展示。
func platformUsage(path string) (free, total int64, err error) {
	return 0, 0, errors.New("diskstat: unsupported on js/wasm")
}
