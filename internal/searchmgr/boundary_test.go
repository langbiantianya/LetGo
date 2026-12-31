// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package searchmgr

import (
	"os/exec"
	"strings"
	"testing"
)

// TestTrayAndEngineDoNotLinkSearchImpl 断言托盘主进程、引擎进程与引擎侧
// 搜索客户端都不链接 internal/search/... 搜索业务实现：托盘只链接进程
// 管理器 internal/searchmgr，引擎只链接客户端 internal/torrentsearch。
func TestTrayAndEngineDoNotLinkSearchImpl(t *testing.T) {
	const implPrefix = "letgo/internal/search/"
	cases := []struct {
		pkg string
		// allow 为允许依赖的精确包名。
		allow map[string]bool
	}{
		{"letgo/internal/searchmgr", nil},
		{"letgo/internal/torrentsearch", nil},
		{"letgo/cmd/letgo-engine", nil},
		{"letgo", nil},
	}
	for _, tc := range cases {
		out, err := exec.Command("go", "list", "-deps", tc.pkg).Output()
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				t.Fatalf("go list -deps %s 失败: %v\n%s", tc.pkg, err, ee.Stderr)
			}
			t.Fatalf("go list -deps %s 失败: %v", tc.pkg, err)
		}
		for _, d := range strings.Split(string(out), "\n") {
			d = strings.TrimSpace(d)
			if strings.HasPrefix(d, implPrefix) && !tc.allow[d] {
				t.Fatalf("%s 不得依赖搜索业务实现 %s", tc.pkg, d)
			}
			if tc.pkg == "letgo" && strings.HasPrefix(d, "letgo/internal/torrentsearch") {
				t.Fatalf("托盘主进程不得依赖引擎侧搜索客户端 %s", d)
			}
		}
	}
}
