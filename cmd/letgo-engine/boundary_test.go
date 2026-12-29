// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package main

import (
	"os/exec"
	"strings"
	"testing"
)

// TestEngineProcessLinksBusinessPackages 守住引擎进程承载核心下载逻辑。
func TestEngineProcessLinksBusinessPackages(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "letgo/cmd/letgo-engine").Output()
	if err != nil {
		t.Fatalf("go list -deps 失败: %v", err)
	}
	deps := map[string]bool{}
	for _, dep := range strings.Split(string(out), "\n") {
		deps[strings.TrimSpace(dep)] = true
	}
	for _, want := range []string{
		"letgo/internal/store",
		"letgo/internal/scheduler",
		"letgo/internal/appservice",
		"letgo/internal/settings",
		"letgo/internal/protocol",
		"letgo/internal/bittorrent",
	} {
		if !deps[want] {
			t.Errorf("引擎进程缺少依赖 %s", want)
		}
	}
}

// TestEngineProcessDoesNotLinkTrayOrUI 守住引擎子进程保持无界面：不得
// 链接托盘、UI、UI 管理或 URL/handoff 等托盘职责。
func TestEngineProcessDoesNotLinkTrayOrUI(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "letgo/cmd/letgo-engine").Output()
	if err != nil {
		t.Fatalf("go list -deps 失败: %v", err)
	}
	forbidden := map[string]bool{
		"letgo/internal/ui":          true,
		"letgo/internal/tray":        true,
		"letgo/internal/uimgr":       true,
		"letgo/internal/enginemgr":   true,
		"letgo/internal/urllauncher": true,
		"letgo/internal/handoff":     true,
	}
	for _, dep := range strings.Split(string(out), "\n") {
		if forbidden[strings.TrimSpace(dep)] {
			t.Fatalf("下载引擎进程不得依赖 %s", strings.TrimSpace(dep))
		}
	}
}
