// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"lgo_download_manager/internal/api"
)

type windowCloseService struct {
	nopClient
	listCalls atomic.Int32
}

func (s *windowCloseService) List(api.StatusFilter, api.TaskSort) ([]*api.Task, error) {
	s.listCalls.Add(1)
	return []*api.Task{{ID: "a", Status: api.StatusDownloading}}, nil
}

// TestHandleWindowCloseSkipsConfirmWithActiveTasks 关闭 UI 窗口只释放/隐藏界面，
// 即使 ConfirmBeforeExit 开启且有下载任务，也直接关闭、不查询活动任务。
func TestHandleWindowCloseSkipsConfirmWithActiveTasks(t *testing.T) {
	oldSettings := GlobalSettings
	t.Cleanup(func() { GlobalSettings = oldSettings })
	GlobalSettings = api.Settings{LightMode: true, ConfirmBeforeExit: true}

	oldQuit := quitUIApp
	quitCalled := make(chan struct{}, 1)
	quitUIApp = func() {
		select {
		case quitCalled <- struct{}{}:
		default:
		}
	}
	t.Cleanup(func() { quitUIApp = oldQuit })

	svc := &windowCloseService{}
	m := &MainWindow{svc: svc}
	first := &mygo.CloseEvent{}
	m.handleWindowClose(first, nil)
	if !first.DefaultPrevented() {
		t.Fatal("首次关闭请求应走 proceedClose 流程")
	}
	if !m.quitting.Load() {
		t.Fatal("轻量模式关闭后 quitting 应置位")
	}
	select {
	case <-quitCalled:
	case <-time.After(2 * time.Second):
		t.Fatal("轻量模式关闭没有请求退出 UI")
	}
	if n := svc.listCalls.Load(); n != 0 {
		t.Fatalf("关闭窗口不应再查询活动任务，List 调用了 %d 次", n)
	}
}

func TestHandleWindowCloseHidesWhenNotLightMode(t *testing.T) {
	oldSettings := GlobalSettings
	t.Cleanup(func() { GlobalSettings = oldSettings })
	GlobalSettings = api.Settings{LightMode: false, ConfirmBeforeExit: true}

	oldQuit := quitUIApp
	quitCalled := make(chan struct{}, 1)
	quitUIApp = func() { quitCalled <- struct{}{} }
	t.Cleanup(func() { quitUIApp = oldQuit })

	svc := &windowCloseService{}
	m := &MainWindow{svc: svc}
	ev := &mygo.CloseEvent{}
	m.handleWindowClose(ev, nil)
	if !ev.DefaultPrevented() {
		t.Fatal("非轻量模式仍由 proceedClose 控制隐藏窗口")
	}
	if m.quitting.Load() {
		t.Fatal("隐藏窗口不应置位 quitting")
	}
	if svc.listCalls.Load() != 0 {
		t.Fatal("隐藏窗口不应查询活动任务")
	}
	select {
	case <-quitCalled:
		t.Fatal("非轻量模式关闭不应退出 UI 进程")
	default:
	}
}

// TestHandleWindowCloseAllowsQuitAfterLightModeClose 回归测试：轻量模式关闭
// 主窗口会触发 App.Quit，而 mygo 退出时还会再次触发窗口 OnClose；主动退出
// 置位后必须放行默认关闭，不能再次 PreventDefault 把 Quit 取消掉。
func TestHandleWindowCloseAllowsQuitAfterLightModeClose(t *testing.T) {
	m := &MainWindow{svc: &windowCloseService{}}
	m.quitting.Store(true)
	quitClose := &mygo.CloseEvent{}
	m.handleWindowClose(quitClose, nil)
	if quitClose.DefaultPrevented() {
		t.Fatal("主动退出时的窗口关闭不应再被 PreventDefault")
	}
}
