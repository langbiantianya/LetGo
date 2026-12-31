// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/internal/rpc"
	"letgo/locales"
)

const searchPluginZipMaxBytes = 4 << 20

// searchPluginsPanel 是实验室页里种子搜索插件管理区的状态与操作。
type searchPluginsPanel struct {
	svc     rpc.Client
	plugins *ui.Signal[[]api.SearchPlugin]
	loading *ui.Signal[bool]
	status  *ui.Signal[string]
}

func newSearchPluginsPanel(svc rpc.Client) *searchPluginsPanel {
	return &searchPluginsPanel{
		svc: svc,
		plugins: ui.NewSignalFunc([]api.SearchPlugin{}, func(a, b []api.SearchPlugin) bool {
			return slices.EqualFunc(a, b, func(x, y api.SearchPlugin) bool {
				return x.File == y.File && x.ID == y.ID && x.Name == y.Name &&
					x.Version == y.Version && x.Description == y.Description &&
					x.Enabled == y.Enabled && x.Error == y.Error &&
					slices.Equal(x.Categories, y.Categories)
			})
		}),
		loading: ui.NewSignal(false),
		status:  ui.NewSignal(""),
	}
}

func cloneSearchPlugins(in []api.SearchPlugin) []api.SearchPlugin {
	out := make([]api.SearchPlugin, 0, len(in))
	for _, p := range in {
		if p.Categories == nil {
			p.Categories = []int{}
		} else {
			p.Categories = append([]int(nil), p.Categories...)
		}
		out = append(out, p)
	}
	return out
}

func (p *searchPluginsPanel) setList(plugins []api.SearchPlugin) {
	p.plugins.Set(cloneSearchPlugins(plugins))
}

func (p *searchPluginsPanel) fail(err error) {
	p.status.Set(err.Error())
	showError(globalWin, err)
}

func (p *searchPluginsPanel) unavailableErr() error {
	if p.svc == nil {
		return errors.New(locales.SettingsSearchPluginsUnavailable())
	}
	return nil
}

// run 在后台执行一次返回最新清单的操作并更新状态。
func (p *searchPluginsPanel) run(fn func(rpc.Client) ([]api.SearchPlugin, error)) {
	if err := p.unavailableErr(); err != nil {
		p.fail(err)
		return
	}
	p.loading.Set(true)
	p.status.Set("")
	go func() {
		plugins, err := fn(p.svc)
		postMain(func() {
			p.loading.Set(false)
			if err != nil {
				p.fail(err)
				return
			}
			p.status.Set("")
			p.setList(plugins)
		})
	}()
}

func (p *searchPluginsPanel) refresh() {
	p.run(func(svc rpc.Client) ([]api.SearchPlugin, error) {
		return svc.SearchPluginsList()
	})
}

func (p *searchPluginsPanel) reload() {
	p.run(func(svc rpc.Client) ([]api.SearchPlugin, error) {
		return svc.SearchPluginsReload()
	})
}

func (p *searchPluginsPanel) setEnabled(item api.SearchPlugin, enabled bool) {
	p.run(func(svc rpc.Client) ([]api.SearchPlugin, error) {
		return svc.SearchPluginSetEnabled(api.SearchPluginSetEnabledParams{File: item.File, Enabled: enabled})
	})
}

func (p *searchPluginsPanel) remove(item api.SearchPlugin) {
	showConfirmDialog(globalWin,
		locales.SettingsSearchPluginsDeleteConfirmTitle(),
		locales.SettingsSearchPluginsDeleteConfirmMessage(item.File),
		locales.SettingsSearchPluginsDeleteBtn(),
		func() {
			p.run(func(svc rpc.Client) ([]api.SearchPlugin, error) {
				return svc.SearchPluginDelete(item.File)
			})
		})
}

func (p *searchPluginsPanel) importZip() {
	if err := p.unavailableErr(); err != nil {
		p.fail(err)
		return
	}
	go func() {
		paths, err := openFileDialog(mygo.OpenDialogOptions{
			Parent:  errorParent(globalWin),
			Title:   locales.SettingsSearchPluginsImportBtn(),
			Filters: []mygo.FileFilter{{Name: locales.SettingsSearchPluginsZipFilter(), Extensions: []string{"zip"}, MIMETypes: []string{"application/zip"}}},
		})
		if err != nil {
			postMain(func() { p.fail(err) })
			return
		}
		if len(paths) == 0 {
			return
		}
		info, err := os.Stat(paths[0])
		if err != nil {
			postMain(func() { p.fail(err) })
			return
		}
		if info.Size() > searchPluginZipMaxBytes {
			postMain(func() { p.fail(errors.New(locales.SettingsSearchPluginsZipTooLarge())) })
			return
		}
		data, err := os.ReadFile(paths[0])
		if err != nil {
			postMain(func() { p.fail(err) })
			return
		}
		postMain(func() {
			p.loading.Set(true)
			p.status.Set("")
		})
		res, err := p.svc.SearchPluginImportZip(data)
		postMain(func() {
			p.loading.Set(false)
			if err != nil {
				p.fail(err)
				return
			}
			p.status.Set("")
			p.setList(res.Plugins)
			showInfoDialog(globalWin,
				locales.SettingsSearchPluginsImportDoneTitle(),
				locales.SettingsSearchPluginsImportDoneMessage(strings.Join(res.Imported, ", ")))
		})
	}()
}

func searchPluginRowKey(p api.SearchPlugin) string {
	return fmt.Sprintf("%s\x00%t\x00%s\x00%s\x00%s\x00%s", p.File, p.Enabled, p.ID, p.Name, p.Version, p.Description)
}

func (p *searchPluginsPanel) view() *ui.FieldElement {
	return ui.Field(locales.SettingsSearchPluginsLabel(), func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				glassButton(locales.SettingsSearchPluginsImportBtn()).
					Disabled(func() bool { return p.loading.Get() }).
					OnClick(p.importZip)
				glassButton(locales.SettingsSearchPluginsReloadBtn()).
					Disabled(func() bool { return p.loading.Get() }).
					OnClick(p.reload)
				ui.Show(p.loading, func() {
					ui.Text(locales.SettingsSearchPluginsLoading()).
						Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Show(func() bool { return p.status.Get() != "" }, func() {
				ui.Text(p.status.Get()).
					Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			})
			ui.Show(func() bool {
				return !p.loading.Get() && len(p.plugins.Get()) == 0 && p.status.Get() == ""
			}, func() {
				ui.Text(locales.SettingsSearchPluginsEmpty()).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.For(p.plugins, searchPluginRowKey, func(item api.SearchPlugin) {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4), s.Padding(s.Pad(8, 10)))).Children(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							title := item.Name
							if title == "" {
								title = item.ID
							}
							if item.Version != "" {
								title += " v" + item.Version
							}
							ui.Text(title).Style(s.Of(s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true)))
							statusKey := locales.SettingsSearchPluginsStatusDisabled()
							if item.Enabled {
								statusKey = locales.SettingsSearchPluginsStatusEnabled()
							}
							ui.Text(statusKey).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							toggleLabel := locales.SettingsSearchPluginsEnableBtn()
							if item.Enabled {
								toggleLabel = locales.SettingsSearchPluginsDisableBtn()
							}
							glassButton(toggleLabel).
								Disabled(func() bool { return p.loading.Get() }).
								OnClick(func() { p.setEnabled(item, !item.Enabled) })
							glassButton(locales.SettingsSearchPluginsDeleteBtn()).
								Disabled(func() bool { return p.loading.Get() }).
								OnClick(func() { p.remove(item) })
						})
						ui.Text(item.File).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						if item.Description != "" {
							ui.Text(item.Description).Style(s.FontSize(12))
						}
						if item.Error != "" {
							ui.Text(item.Error).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
						}
					})
				})
			})
		})
	}).Description(func() string { return locales.SettingsSearchPluginsDesc() })
}
