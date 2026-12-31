// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/internal/rpc"
	"letgo/locales"
)

// torrentSearchState 是应用内种子搜索页的长期状态：信号由主线程读写，
// 网络请求在后台 goroutine 执行，结果经 m.post 投递回主线程，并用 seq
// 丢弃已取消或过期的请求响应。
type torrentSearchState struct {
	svc  rpc.Client
	post func(func())

	query         *ui.Signal[string]
	categoryLabel *ui.Signal[string]
	results       *ui.Signal[[]api.TorrentSearchItem]
	loading       *ui.Signal[bool]
	status        *ui.Signal[string]
	notice        *ui.Signal[string]

	mu     sync.Mutex
	seq    uint64
	cancel context.CancelFunc
}

func newTorrentSearchState(svc rpc.Client, post func(func())) *torrentSearchState {
	if post == nil {
		post = func(fn func()) { fn() }
	}
	return &torrentSearchState{
		svc:           svc,
		post:          post,
		query:         ui.NewSignal(""),
		categoryLabel: ui.NewSignal(locales.MainFilterAll()),
		results:       ui.NewSignalFunc([]api.TorrentSearchItem{}, slices.Equal),
		loading:       ui.NewSignal(false),
		status:        ui.NewSignal(locales.TorrentSearchPrompt()),
		notice:        ui.NewSignal(""),
	}
}

// torrentSearchCategoryLabels 与公开索引的一级分类码一一对应（不含成人分类）。
func torrentSearchCategoryLabels() []string {
	return []string{
		locales.MainFilterAll(),
		locales.TorrentSearchCategoryAudio(),
		locales.TorrentSearchCategoryVideo(),
		locales.TorrentSearchCategoryApps(),
		locales.TorrentSearchCategoryGames(),
		locales.TorrentSearchCategoryOther(),
	}
}

var torrentSearchCategoryCodes = []int{0, 100, 200, 300, 400, 600}

func torrentSearchCategoryCode(label string) int {
	labels := torrentSearchCategoryLabels()
	for i, l := range labels {
		if l == label {
			return torrentSearchCategoryCodes[i]
		}
	}
	return 0
}

func torrentSearchCategoryLabelForCode(code int) string {
	for i, c := range torrentSearchCategoryCodes {
		if c == code {
			return torrentSearchCategoryLabels()[i]
		}
	}
	return locales.MainFilterAll()
}

// relocalizeCategory 在切换界面语言后把分类标签换算到新语言（保留分类码）。
// 只在主线程的非绑定上下文（如 applyLanguage）调用。
func (ts *torrentSearchState) relocalizeCategory() {
	if ts == nil {
		return
	}
	code := torrentSearchCategoryCode(ts.categoryLabel.Peek())
	ts.categoryLabel.Set(torrentSearchCategoryLabelForCode(code))
}

func (ts *torrentSearchState) cancelPending() {
	if ts == nil {
		return
	}
	ts.mu.Lock()
	ts.seq++
	if ts.cancel != nil {
		ts.cancel()
		ts.cancel = nil
	}
	ts.mu.Unlock()
}

func (ts *torrentSearchState) runSearch() {
	q := strings.TrimSpace(ts.query.Peek())
	if q == "" || ts.svc == nil {
		return
	}
	cat := torrentSearchCategoryCode(ts.categoryLabel.Peek())

	ts.mu.Lock()
	if ts.cancel != nil {
		ts.cancel()
	}
	// rpc.Client.SearchTorrents 无 ctx 参数（内部有 30s RPC 超时，搜索源另有 15s
	// 超时）；本地 cancel 用于标记作废，响应回来后按 seq 丢弃。
	_, cancel := context.WithCancel(context.Background())
	ts.cancel = cancel
	ts.seq++
	seq := ts.seq
	ts.mu.Unlock()

	ts.results.Set([]api.TorrentSearchItem{})
	ts.notice.Set("")
	ts.loading.Set(true)
	ts.status.Set(locales.TorrentSearchSearching())

	svc := ts.svc
	go func() {
		defer cancel()
		items, err := svc.SearchTorrents(api.SearchTorrentsParams{Query: q, Category: cat})
		ts.mu.Lock()
		stale := seq != ts.seq
		ts.mu.Unlock()
		if stale {
			return
		}
		ts.post(func() {
			ts.mu.Lock()
			current := seq == ts.seq
			ts.mu.Unlock()
			if !current {
				return
			}
			ts.loading.Set(false)
			if err != nil {
				ts.results.Set([]api.TorrentSearchItem{})
				ts.status.Set(locales.TorrentSearchFailed(err.Error()))
				return
			}
			if items == nil {
				items = []api.TorrentSearchItem{}
			}
			ts.results.Set(items)
			if len(items) == 0 {
				ts.status.Set(locales.TorrentSearchEmpty())
			} else {
				ts.status.Set(locales.MainToolbarSearchResults(strconv.Itoa(len(items))))
			}
		})
	}()
}

// openTorrentSearch 切到应用内种子搜索页（开关关闭时不响应）。
func (m *MainWindow) openTorrentSearch() {
	if m.torrentSearchOn == nil || !m.torrentSearchOn.Peek() {
		return
	}
	if m.torrentSearchPage != nil {
		m.torrentSearchPage.Set(true)
	}
}

// closeTorrentSearch 返回主任务视图，并取消尚未完成的搜索请求。
func (m *MainWindow) closeTorrentSearch() {
	if m.torrentSearchPage != nil {
		m.torrentSearchPage.Set(false)
	}
	if m.ts != nil {
		m.ts.cancelPending()
		m.ts.loading.Set(false)
	}
}

// viewTorrentSearch 渲染整窗种子搜索页：返回栏 + 关键词/分类搜索 + 结果列表。
// 与设置页一样使用整窗切换，避免主任务工具栏的批量操作误作用于后台任务。
func (m *MainWindow) viewTorrentSearch() {
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if m.tsInput.Valid() {
			m.tsInput.Focus()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		m.closeTorrentSearch()
	})
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12))).Children(func() {
		ui.DynamicOn(m.torrentSearchRevision.Get, func(uint64) {
			m.buildTorrentSearchPage()
		})
	})
}

func (m *MainWindow) buildTorrentSearchPage() {
	ts := m.ts
	on := func() bool { return m.glassOn() }
	ui.Column().Style(
		s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Gap(12), s.Padding(16)),
		s.Dynamic(func() s.Attr {
			if on() {
				return s.Of(s.Radius(themeCardRadius(16)), s.Overflow(s.Clip))
			}
			return s.Of()
		}),
	).MaterialFunc(func() ui.Material {
		if on() {
			return glass.Glass{Clarity: 0.15}
		}
		return nil
	}).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			iconButton(iconBack, locales.SettingsHeaderBack(), locales.SettingsHeaderBack(), func() {
				m.closeTorrentSearch()
			})
			ui.Text(locales.MainToolbarTorrentSearch()).Style(s.FontWeight(s.Bold))
		})
		ui.Text(locales.TorrentSearchSourceHint()).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			glassTextInput(ts.query).
				Placeholder(locales.TorrentSearchPlaceholder()).
				OnSubmit(func() { ts.runSearch() }).
				Style(s.Grow(1)).
				Ref(&m.tsInput)
			glassSelect(ts.categoryLabel, func() []string { return torrentSearchCategoryLabels() }).
				Label(locales.TorrentSearchCategory()).
				Style(s.Width(150))
			ui.PrimaryButton(locales.TorrentSearchButton()).
				Style(s.Padding(s.Pad(8, 16))).
				Disabled(func() bool { return ts.loading.Get() }).
				OnClick(func() { ts.runSearch() })
		})

		ui.Text(func() string { return ts.status.Get() }).
			Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		ui.Show(func() bool { return ts.notice.Get() != "" }, func() {
			ui.Text(func() string { return ts.notice.Get() }).
				Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		})

		ui.ScrollView().Style(s.Grow(1), s.MinHeight(220)).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				ui.For(ts.results, func(it api.TorrentSearchItem) string { return it.InfoHash }, func(it api.TorrentSearchItem) {
					m.torrentSearchResultRow(it)
				})
			})
		})
	})
}

func (m *MainWindow) torrentSearchResultRow(it api.TorrentSearchItem) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(s.Pad(10, 12)))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Text(it.Name).Style(s.Of(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true)))
			if it.Status == "vip" || it.Status == "trusted" {
				ui.Text(strings.ToUpper(it.Status)).Style(s.Of(s.FontSize(11), s.TextColor(s.Palette.Accent)))
			}
		})
		date := "—"
		if it.Added > 0 {
			date = time.Unix(it.Added, 0).Format("2006-01-02")
		}
		ui.Text(locales.TorrentSearchMeta(
			formatBytes(it.Size), strconv.Itoa(it.Seeders), strconv.Itoa(it.Leechers), date,
		)).Style(s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)))
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			glassPrimaryButton(locales.TorrentSearchDownload()).OnClick(func() {
				if m.svc != nil {
					showAddTaskDialogWithPreset(m.win, m.svc, addTaskPreset{URL: it.Magnet})
				}
			})
			glassButton(locales.TorrentSearchCopyMagnet()).OnClick(func() {
				writeClipboardText(it.Magnet)
				m.ts.notice.Set(locales.WebCopied())
			})
		})
		ui.Divider()
	})
}
