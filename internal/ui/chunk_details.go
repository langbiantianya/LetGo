// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/internal/rpc"

	"letgo/locales"
)

// httpDetailsPanel 是 HTTP/FTP 等普通任务的详情面板：状态/进度/速度/
// ETA/错误/续传/校验字段随事件流实时刷新，顶部提供暂停/继续/删除操作。
// 引擎内部的分块布局（分块数、最小分块与分块热力图）属于实现细节，
// 不向用户展示。
type httpDetailsPanel struct {
	svc  rpc.Client
	task *api.Task
	win  *mygo.Window

	curSpeed float64

	lblStatus       *ui.Signal[string]
	lblProgress     *ui.Signal[string]
	lblSpeed        *ui.Signal[string]
	lblEta          *ui.Signal[string]
	lblError        *ui.Signal[string]
	lblResume       *ui.Signal[string]
	lblDigest       *ui.Signal[string]
	lblETag         *ui.Signal[string]
	lblLastModified *ui.Signal[string]
	showStart       *ui.Signal[bool]
	showPause       *ui.Signal[bool]
	showError       *ui.Signal[bool]
}

func newHTTPDetailsPanel(t *api.Task, svc rpc.Client) *httpDetailsPanel {
	p := &httpDetailsPanel{
		svc:             svc,
		lblStatus:       ui.NewSignal(""),
		lblProgress:     ui.NewSignal(""),
		lblSpeed:        ui.NewSignal(""),
		lblEta:          ui.NewSignal(""),
		lblError:        ui.NewSignal(""),
		lblResume:       ui.NewSignal(""),
		lblDigest:       ui.NewSignal(""),
		lblETag:         ui.NewSignal(""),
		lblLastModified: ui.NewSignal(""),
		showStart:       ui.NewSignal(false),
		showPause:       ui.NewSignal(false),
		showError:       ui.NewSignal(false),
	}
	if t != nil {
		cp := *t
		p.task = &cp
	}
	p.refresh()
	return p
}

func taskStatusText(t *api.Task) string {
	if t == nil {
		return "-"
	}
	switch t.Status {
	case api.StatusPending:
		return locales.TaskRowStatusPending()
	case api.StatusDownloading:
		return locales.TaskRowStatusDownloading()
	case api.StatusPaused:
		return locales.TaskRowStatusPaused()
	case api.StatusSeeding:
		return locales.TaskRowStatusSeeding()
	case api.StatusCompleted:
		return locales.TaskRowStatusCompleted()
	case api.StatusFileLost:
		return locales.TaskRowStatusFilelost()
	case api.StatusFailed:
		if reason := errorKindText(t.ErrorKind); reason != "" {
			return locales.TaskRowStatusFailedWith(reason)
		}
		return locales.TaskRowStatusFailed()
	}
	return string(t.Status)
}

func (p *httpDetailsPanel) refresh() {
	t := p.task
	if t == nil {
		return
	}
	p.lblStatus.Set(locales.DetailsStatus(taskStatusText(t)))
	progress := "-"
	if t.TotalSize > 0 {
		progress = fmt.Sprintf("%.1f%%", float64(t.Downloaded)*100/float64(t.TotalSize))
	}
	p.lblProgress.Set(locales.DetailsProgress(
		progress, formatBytes(t.Downloaded), taskSizeText(t.TotalSize)))
	p.lblSpeed.Set(locales.DetailsSpeed(formatBPS(p.curSpeed)))
	p.lblEta.Set(locales.DetailsEta(etaText(t, p.curSpeed)))
	if t.ErrorMessage != "" {
		p.lblError.Set(locales.DetailsError(t.ErrorMessage))
		p.showError.Set(true)
	} else {
		p.lblError.Set("")
		p.showError.Set(false)
	}
	resume := locales.DetailsNo()
	if t.SupportRange {
		resume = locales.DetailsYes()
	}
	p.lblResume.Set(locales.DetailsResume(resume))
	digest := "-"
	if t.Digest != "" {
		digest = t.Digest
		if t.DigestAlgorithm != "" {
			digest = t.DigestAlgorithm + ": " + t.Digest
		}
	}
	p.lblDigest.Set(locales.DetailsDigest(digest))
	etag := t.ETag
	if etag == "" {
		etag = "-"
	}
	p.lblETag.Set(locales.DetailsETag(etag))
	lastModified := t.LastModified
	if lastModified == "" {
		lastModified = "-"
	}
	p.lblLastModified.Set(locales.DetailsLastModified(lastModified))
	p.showPause.Set(t.Status == api.StatusDownloading)
	p.showStart.Set(t.Status == api.StatusPending || t.Status == api.StatusPaused ||
		t.Status == api.StatusFailed || t.Status == api.StatusFileLost)
}

// updateTask 用事件里的任务快照刷新面板；hasSpeed 为真时同时更新速度读数。
func (p *httpDetailsPanel) updateTask(t *api.Task, speed float64, hasSpeed bool) {
	if t == nil {
		return
	}
	cp := *t
	p.task = &cp
	if hasSpeed {
		p.curSpeed = speed
	} else if cp.Status != api.StatusDownloading && cp.Status != api.StatusPending {
		p.curSpeed = 0
	}
	p.refresh()
}

func (p *httpDetailsPanel) view() {
	t := p.task
	if t == nil {
		return
	}
	titleStr := locales.DetailsTitle(taskName(t))
	liquidGlassWindow(func() { p.viewContent(titleStr, t) })
}

func (p *httpDetailsPanel) viewContent(titleStr string, t *api.Task) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8), s.Padding(12))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Text(titleStr).Style(s.Of(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1)))
			ui.Show(func() bool { return p.showStart.Get() }, func() {
				glassButton(locales.TaskRowActionStart()).OnClick(func() { p.start() })
			})
			ui.Show(func() bool { return p.showPause.Get() }, func() {
				glassButton(locales.TaskRowActionPause()).OnClick(func() { p.pause() })
			})
			glassButton(locales.TaskRowActionDelete()).OnClick(func() { p.deleteSelf() })
		})
		ui.Divider()
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Of(s.Gap(4))).Children(func() {
				ui.Text(func() string { return p.lblStatus.Get() })
				ui.Text(func() string { return p.lblProgress.Get() })
				ui.Text(func() string { return p.lblSpeed.Get() })
				ui.Text(func() string { return p.lblEta.Get() })
				ui.Show(func() bool { return p.showError.Get() }, func() {
					ui.Text(func() string { return p.lblError.Get() }).
						Style(s.Of(s.TextColor(s.Palette.Danger)))
				})
				ui.Divider()
				ui.Text(locales.DetailsUrl(t.URL))
				ui.Text(locales.DetailsProtocol(t.Protocol))
				ui.Text(locales.DetailsPath(t.SavePath))
				ui.Text(locales.DetailsCreatedAt(formatTime(t.CreatedAt)))
				ui.Text(locales.DetailsCompletedAt(formatTime(t.CompletedAt)))
				ui.Text(uaForTask(t))
				ui.Divider()
				ui.Text(func() string { return p.lblResume.Get() })
				ui.Text(func() string { return p.lblDigest.Get() })
				ui.Text(func() string { return p.lblETag.Get() })
				ui.Text(func() string { return p.lblLastModified.Get() })
			})
		})
	})
}

func (p *httpDetailsPanel) start() {
	if p.svc == nil || p.task == nil {
		return
	}
	id := p.task.ID
	prev := p.task.Status
	p.task.Status = api.StatusDownloading
	p.refresh()
	if err := p.svc.Start(id); err != nil {
		p.task.Status = prev
		p.refresh()
		showError(p.win, err)
	}
}

func (p *httpDetailsPanel) pause() {
	if p.svc == nil || p.task == nil {
		return
	}
	id := p.task.ID
	prev := p.task.Status
	p.task.Status = api.StatusPaused
	p.refresh()
	if err := p.svc.Pause(id); err != nil {
		p.task.Status = prev
		p.refresh()
		showError(p.win, err)
	}
}

func (p *httpDetailsPanel) deleteSelf() {
	if p.svc == nil || p.task == nil {
		return
	}
	cp := *p.task
	confirmDeleteWith(&cp, p.svc, func() {
		if p.win != nil {
			p.win.Close()
		}
	})
}

// showChunkDetails 打开一个窗口，展示任务详情。
//
// HTTP/FTP 等任务展示通用状态、进度、路径与续传/校验字段；BT 任务换一套
// 面板——种子哈希、分片、上下行速度、peer 构成、tracker 与文件清单
// (参见 bt_details.go),与 qBittorrent / aria2 的 BT 信息面板一致。
//
// 一个任务只开一个详情窗口:已经开着的把老窗口置前(参见
// details_window.go),不再新开一个。
//
// 返回值是本次新建的 BT 面板(非 BT 任务、或者窗口已存在时为 nil),
// 供测试断言渲染内容。
func showChunkDetails(t *api.Task, svc rpc.Client, parent *mygo.Window) *btDetailsPanel {
	if isBittorrentTask(t) {
		return showBTDetails(t, svc, parent)
	}
	// 同一任务已经开着详情窗口:置前即可,别再开一个一模一样的。
	if focusExistingDetails(t.ID) {
		return nil
	}
	p := newHTTPDetailsPanel(t, svc)
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     locales.DetailsTitle(taskName(t)),
		Width:     640,
		Height:    460,
		MinWidth:  560,
		MinHeight: 360,
		Parent:    parent,
		Content:   ui.View(p.view),
	})
	p.win = w
	w.Show()

	// 先订阅业务事件流拿到 unsub，再登记窗口（登记时会挂上 OnClosed），
	// 保证窗口关闭时取消订阅。
	ch, unsub := svc.Subscribe()
	events := newUIEventPump(w.Update, func(ev api.Event) {
		speed := 0.0
		hasSpeed := ev.Why == "progress"
		if hasSpeed {
			speed = ev.SpeedBPS
		}
		p.updateTask(ev.Task, speed, hasSpeed)
	})
	registerDetailsWindow(t.ID, w, func() {
		events.stop()
		unsub()
	})
	go func() {
		for ev := range ch {
			if ev.Task == nil || ev.Task.ID != t.ID {
				continue
			}
			events.enqueue(ev)
		}
	}()
	return nil
}

// uaForTask 返回应用于该任务下载的 User-Agent 字符串。
func uaForTask(t *api.Task) string {
	if t.AuthData == "" {
		return locales.DetailsUaDefault()
	}
	var a struct {
		UserAgent string `json:"UserAgent"`
	}
	if err := json.Unmarshal([]byte(t.AuthData), &a); err == nil && a.UserAgent != "" {
		return locales.DetailsUaUsed(a.UserAgent)
	}
	return locales.DetailsUaDefault()
}

// taskName 返回任务保存路径中的文件名部分。
func taskName(t *api.Task) string {
	return filepath.Base(t.SavePath)
}
