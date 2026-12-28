// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"lgo_download_manager/internal/api"
	"lgo_download_manager/locales"
)

// TestHTTPDetailsPanelShowsFieldsAndUpdates 校验 HTTP 详情面板展示状态、
// 进度、速度、ETA、错误、续传/校验字段，并随事件快照更新；引擎内部
// 的分块信息（分块数、最小分块、文件分块热力图）不向用户展示。
func TestHTTPDetailsPanelShowsFieldsAndUpdates(t *testing.T) {
	setTestLocale(t, "zh-Hans")
	tk := &api.Task{
		ID: "http-1", URL: "https://example.com/a.bin", SavePath: "/tmp/a.bin",
		Protocol: "http", Status: api.StatusDownloading,
		TotalSize: 1000, Downloaded: 250, ChunkCount: 4, MinChunkSize: 256,
		SupportRange: true, DigestAlgorithm: "md5", Digest: "abc",
		ETag: `"etag-1"`, LastModified: "Wed, 01 Jan 2026 00:00:00 GMT",
		ChunkProgress: []int64{250, 0, 0, 0},
	}
	p := newHTTPDetailsPanel(tk, nopClient{})
	if got := p.lblStatus.Peek(); got != locales.DetailsStatus(locales.TaskRowStatusDownloading()) {
		t.Fatalf("status = %q", got)
	}
	if got := p.lblProgress.Peek(); got != locales.DetailsProgress("25.0%", "250 B", "1000 B") {
		t.Fatalf("progress = %q", got)
	}
	if got := p.lblResume.Peek(); got != locales.DetailsResume(locales.DetailsYes()) {
		t.Fatalf("resume = %q", got)
	}
	if got := p.lblDigest.Peek(); got != locales.DetailsDigest("md5: abc") {
		t.Fatalf("digest = %q", got)
	}
	if got := p.lblETag.Peek(); got != locales.DetailsETag(`"etag-1"`) {
		t.Fatalf("etag = %q", got)
	}
	if got := p.lblLastModified.Peek(); got != locales.DetailsLastModified("Wed, 01 Jan 2026 00:00:00 GMT") {
		t.Fatalf("last-modified = %q", got)
	}
	if !p.showPause.Peek() || p.showStart.Peek() {
		t.Fatalf("downloading 按钮可见性错误: start=%v pause=%v", p.showStart.Peek(), p.showPause.Peek())
	}

	tt := ui.NewTester(func() { p.view() }, 640, 480)
	tt.Frame()
	for _, want := range []string{
		p.lblStatus.Peek(), p.lblProgress.Peek(), p.lblResume.Peek(),
		p.lblDigest.Peek(), p.lblETag.Peek(), p.lblLastModified.Peek(),
	} {
		if !tt.HasText(want) {
			t.Errorf("HTTP 详情缺少字段 %q", want)
		}
	}
	for _, gone := range []string{
		locales.DetailsSectionChunks(),
		locales.DetailsChunksCount("4"),
		locales.DetailsMinChunk("256 B"),
	} {
		if tt.HasText(gone) {
			t.Errorf("HTTP 详情不应展示分块相关内容 %q", gone)
		}
	}

	paused := *tk
	paused.Status = api.StatusPaused
	paused.ErrorMessage = "boom"
	p.updateTask(&paused, 0, false)
	if got := p.lblStatus.Peek(); got != locales.DetailsStatus(locales.TaskRowStatusPaused()) {
		t.Fatalf("paused status = %q", got)
	}
	if !p.showStart.Peek() || p.showPause.Peek() {
		t.Fatalf("paused 按钮可见性错误: start=%v pause=%v", p.showStart.Peek(), p.showPause.Peek())
	}
	if !p.showError.Peek() || p.lblError.Peek() != locales.DetailsError("boom") {
		t.Fatalf("error row = %q (shown=%v)", p.lblError.Peek(), p.showError.Peek())
	}

	running := *tk
	running.Downloaded = 500
	p.updateTask(&running, 2048, true)
	if got := p.lblSpeed.Peek(); got != locales.DetailsSpeed("2.0 KB/s") {
		t.Fatalf("speed = %q", got)
	}
	if got := p.lblProgress.Peek(); got != locales.DetailsProgress("50.0%", "500 B", "1000 B") {
		t.Fatalf("progress after update = %q", got)
	}
}

// TestHTTPDetailsPanelActions 校验详情窗口上的暂停/继续/删除会调用业务侧。
func TestHTTPDetailsPanelActions(t *testing.T) {
	setTestLocale(t, "en")
	svc := &rowActionSvc{}
	tk := &api.Task{ID: "http-act", URL: "https://example.com/a.bin", SavePath: "/tmp/a.bin",
		Status: api.StatusPaused}
	p := newHTTPDetailsPanel(tk, svc)

	p.start()
	if got := svc.startCalls(); len(got) != 1 || got[0] != "http-act" {
		t.Fatalf("start calls = %v", got)
	}
	if p.task.Status != api.StatusDownloading {
		t.Fatalf("optimistic status = %v, want Downloading", p.task.Status)
	}

	p.pause()
	if got := svc.pauseCalls(); len(got) != 1 || got[0] != "http-act" {
		t.Fatalf("pause calls = %v", got)
	}
	if p.task.Status != api.StatusPaused {
		t.Fatalf("optimistic status = %v, want Paused", p.task.Status)
	}

	stubDeleteChoice(t, 1, nil)
	p.deleteSelf()
	if got := svc.deleteCalls(); len(got) != 1 || got[0] != "http-act" {
		t.Fatalf("delete calls = %v", got)
	}
	if files := svc.deleteFilesCalls(); len(files) != 1 || !files[0] {
		t.Fatalf("delete files = %v, want [true]", files)
	}
}

// TestBTDetailsPanelActionButtons 校验 BT 详情面板按任务状态显示操作按钮，
// 且各操作转发到业务侧。
func TestBTDetailsPanelActionButtons(t *testing.T) {
	setTestLocale(t, "en")
	svc := &rowActionSvc{}
	tk := &api.Task{ID: "bt-act", URL: "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567",
		SavePath: "/tmp/bt-act", Protocol: "bt", Status: api.StatusPaused}
	p := newBTDetailsPanel(tk)
	p.svc = svc
	if !p.showStart.Peek() || p.showPause.Peek() {
		t.Fatalf("paused 按钮可见性错误: start=%v pause=%v", p.showStart.Peek(), p.showPause.Peek())
	}

	p.start()
	if got := svc.startCalls(); len(got) != 1 || got[0] != "bt-act" {
		t.Fatalf("bt start calls = %v", got)
	}
	if !p.showPause.Peek() || p.showStart.Peek() {
		t.Fatalf("start 后按钮可见性错误: start=%v pause=%v", p.showStart.Peek(), p.showPause.Peek())
	}

	running := *tk
	running.Status = api.StatusDownloading
	p.updateTask(&running)
	p.pause()
	if got := svc.pauseCalls(); len(got) != 1 || got[0] != "bt-act" {
		t.Fatalf("bt pause calls = %v", got)
	}

	seeding := *tk
	seeding.Status = api.StatusSeeding
	p.updateTask(&seeding)
	if !p.showStopSeeding.Peek() || p.showStart.Peek() {
		t.Fatalf("seeding 按钮可见性错误: start=%v stop=%v", p.showStart.Peek(), p.showStopSeeding.Peek())
	}
	p.stopSeeding()
	if got := svc.stopSeedingCalls(); len(got) != 1 || got[0] != "bt-act" {
		t.Fatalf("bt stopSeeding calls = %v", got)
	}

	completed := *tk
	completed.Status = api.StatusCompleted
	p.updateTask(&completed)
	if !p.showResumeSeeding.Peek() || p.showStopSeeding.Peek() {
		t.Fatalf("completed 按钮可见性错误: resume=%v stop=%v", p.showResumeSeeding.Peek(), p.showStopSeeding.Peek())
	}
	p.resumeSeeding()
	if got := svc.resumeSeedingCalls(); len(got) != 1 || got[0] != "bt-act" {
		t.Fatalf("bt resumeSeeding calls = %v", got)
	}

	stubDeleteChoice(t, 0, nil)
	p.deleteSelf()
	if got := svc.deleteCalls(); len(got) != 1 || got[0] != "bt-act" {
		t.Fatalf("bt delete calls = %v", got)
	}
}
