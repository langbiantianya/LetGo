// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
)

// glassActive 报告当前是否使用玻璃主题（Liquid Glass 已并入主题选择，
// 不再是独立开关）；在响应式上下文中读取会订阅主题/日夜信号。
func glassActive() bool { return glassThemeActive() }

// glassActivePeek 是非响应式快照。
func glassActivePeek() bool { return glassThemeActivePeek() }

// glassWhenActive 只在玻璃主题下附加样式，其它主题保持原生外观不变。
func glassWhenActive(el ui.Element, attrs ...s.Attr) ui.Element {
	return el.Style(s.Dynamic(func() s.Attr {
		if !glassActive() {
			return s.Of()
		}
		return s.Of(attrs...)
	}))
}

func glassInputAttrs() []s.Attr {
	return []s.Attr{
		s.Background(s.Transparent),
		s.BorderColor(s.Palette.Text.Alpha(0.22)),
		s.Hover(s.BorderColor(s.Palette.Text.Alpha(0.38))),
		s.Focused(s.BorderColor(s.Palette.Accent)),
		s.Invalid(s.BorderColor(s.Palette.Danger)),
	}
}

func spaceInput(el ui.Element) ui.Element {
	return el.Style(s.Padding(s.Pad(8, 12)))
}

func glassButton[V ui.StringValue](label V) ui.Element {
	el := ui.Button(label).Style(s.Padding(s.Pad(8, 16)))
	glassWhenActive(el,
		s.Background(s.Transparent),
		s.Hover(s.Background(s.Palette.Text.Alpha(0.08))),
		s.Pressed(s.Background(s.Palette.Text.Alpha(0.14))),
	)
	return journalSoftHover(el)
}

func glassPrimaryButton[V ui.StringValue](label V) ui.Element {
	return ui.PrimaryButton(label).Style(s.Padding(s.Pad(8, 16)))
}

// win2000InputSurfaceBG 是 Win2000 主题输入框的经典白底（夜间为深底），
// 用 LightDark 让跟随系统时也能随生效的深浅自动取色。
var win2000InputSurfaceBG = s.LightDark(s.Hex("#ffffff"), s.Hex("#1f1f1f"))

// win2000InputSurface 让 Win2000 主题下的输入框/下拉框保持经典的白底
// （夜间为深底）；Surface 在该主题里是按钮面板的面板色。
func win2000InputSurface(el ui.Element) ui.Element {
	return el.Style(s.Dynamic(func() s.Attr {
		if api.NormalizeTheme(themeStyleSignal.Get()) == api.ThemeWin2000 {
			return s.Of(s.Background(win2000InputSurfaceBG))
		}
		return s.Of()
	}))
}

func glassTextInput(value *ui.Signal[string]) *ui.TextInputElement {
	el := ui.TextInput(value)
	el.Element = win2000InputSurface(glassWhenActive(spaceInput(el.Element), glassInputAttrs()...))
	return el
}

func glassTextArea(value *ui.Signal[string]) *ui.TextAreaElement {
	el := ui.TextArea(value)
	el.Element = win2000InputSurface(glassWhenActive(spaceInput(el.Element), glassInputAttrs()...))
	return el
}

func readSelectOptions[V ui.ListValue[string]](options V) []string {
	switch x := any(options).(type) {
	case []string:
		return x
	case func() []string:
		return ui.Untrack(x)
	case *ui.Signal[[]string]:
		return x.Peek()
	case *ui.Memo[[]string]:
		return x.Peek()
	case *ui.Async[[]string]:
		return x.Peek()
	}
	return nil
}

func selectArrow() ui.Element {
	el := ui.Box().Style(s.Width(10), s.Height(10), s.NoShrink(true), s.AlignSelf(s.Center))
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		var path ui.Path
		if journalThemeActivePeek() {
			path.MoveTo(r.X+r.W*0.06, r.Y+r.H*0.28)
			path.QuadTo(r.X+r.W*0.28, r.Y+r.H*0.52, r.X+r.W*0.52, r.Y+r.H*0.76)
			path.QuadTo(r.X+r.W*0.72, r.Y+r.H*0.52, r.X+r.W*0.95, r.Y+r.H*0.26)
			p.StrokePath(&path, 1.45, s.Palette.TextMuted)
			return
		}
		path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
		p.StrokePath(&path, 1.5, s.Palette.TextMuted)
	})
	return el
}

func glassSelect[V ui.ListValue[string]](selected *ui.Signal[string], options V) ui.Element {
	sel := ui.SelectBase(selected)
	trigger := win2000InputSurface(sel.Trigger).
		Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Gap(8), s.NoShrink(true), s.MinWidth(140),
			s.Padding(s.Pad(8, 14)), s.Radius(func() float32 { return themeControlRadius(6) }),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
		)
	glassWhenActive(trigger,
		s.Background(s.Transparent),
		s.BorderColor(s.Palette.Text.Alpha(0.22)),
		s.Hover(s.Background(s.Palette.Text.Alpha(0.08)), s.BorderColor(s.Palette.Text.Alpha(0.38))),
		s.Pressed(s.Background(s.Palette.Text.Alpha(0.14))),
	)
	journalSoftHover(trigger)
	trigger.Children(func() {
		ui.Text(selected).Style(s.SingleLine(true))
		selectArrow()
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Direction(s.Vertical),
			s.Padding(s.Pad(8)), s.Gap(4), s.Radius(func() float32 { return themeControlRadius(12) }),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.22)}),
			s.Overflow(s.Scroll), s.MaxHeight(320),
		)
		glassWhenActive(panel, s.BorderColor(s.Palette.Text.Alpha(0.18)))
		panel.MaterialFunc(func() ui.Material {
			if !glassActive() {
				return nil
			}
			return glass.Glass{Clarity: 0.1}
		})
		for _, o := range readSelectOptions(options) {
			item := sel.Item(o).Label(o)
			item.Style(
				s.Direction(s.Horizontal), s.Align(s.Center),
				s.Gap(10), s.Padding(s.Pad(8, 12)), s.MinHeight(34),
				s.Radius(6), s.NoShrink(true),
				s.Focused(
					s.Background(s.Palette.Accent),
					s.TextColor(s.Palette.AccentText),
				),
			)
			journalWhenActive(item,
				s.Focused(
					s.Background(s.Palette.Accent.Alpha(0.16)),
					s.TextColor(s.Palette.Text),
				),
			)
			item.Children(func() {
				ui.Text(func() string {
					if selected.Get() == o {
						return "✓"
					}
					return ""
				}).Style(s.Width(12), s.NoShrink(true))
				ui.Text(o)
			})
		}
	})
	return trigger
}

func glassTabs(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	ch := ui.Tabs(selected, labels...)
	ch.Element = glassWhenActive(ch.Element.Style(s.Gap(8)), s.Background(s.Transparent))
	for i := range labels {
		item := ch.Choice(i).Style(s.Padding(s.Pad(10, 14)))
		glassWhenActive(item,
			s.Background(s.Transparent),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.06))),
		)
		journalSoftHover(item)
	}
	return ch
}

func glassSidebar(selected *ui.Signal[string], fn func()) ui.Element {
	// 侧栏列表本身始终透明：玻璃主题由外层玻璃面板承托，非玻璃主题直接
	// 露出窗口背景，不再给侧栏整块铺一层 Surface 底色。
	// 关闭 Sidebar 自带的独立滚动，由外层统一滚动筛选与分组两个分区，
	// 避免窗口变小时只有其中一个分区能滚动。
	return ui.Sidebar(selected, fn).Style(s.Gap(5), s.Background(s.Transparent), s.Overflow(s.Visible))
}

func glassSidebarItemSelected[V ui.StringValue](selected *ui.Signal[string], id string, icon *ui.SVG, label V) ui.Element {
	el := ui.SidebarItem(id, icon, label).Style(s.Padding(s.Pad(8, 10)))
	return el.Style(s.Dynamic(func() s.Attr {
		if journalThemeActive() {
			if selected.Get() == id {
				return s.Of(s.Hover(s.Background(s.Palette.Selection)))
			}
			return s.Of(
				s.Background(s.Transparent),
				s.Hover(s.Background(s.Palette.Accent.Alpha(0.13))),
			)
		}
		if !glassActive() {
			return s.Of()
		}
		if selected.Get() == id {
			return s.Of(
				s.Background(s.Palette.Accent.Alpha(0.82)),
				s.Hover(s.Background(s.Palette.Accent)),
				s.TextColor(s.Palette.AccentText),
			)
		}
		return s.Of(
			s.Background(s.Transparent),
			s.Hover(s.Background(s.Palette.Text.Alpha(0.08))),
		)
	}))
}

func glassCollapsible(label string, open *ui.Signal[bool], fn func()) ui.Element {
	return ui.Collapsible(label, open, fn).Style(s.Gap(6))
}

func glassForm(fn func()) ui.Element {
	return ui.Form(fn).Style(s.Gap(16))
}

func glassSwitch(on *ui.Signal[bool], label string) ui.Element {
	return ui.Switch(on, label)
}

func glassCheckbox(checked *ui.Signal[bool], label string) ui.Element {
	return ui.Checkbox(checked, label)
}

func glassDateInput(date *ui.Signal[time.Time]) ui.Element {
	return win2000InputSurface(glassWhenActive(spaceInput(ui.DateInput(date)), glassInputAttrs()...))
}

func glassTimeInput(tm *ui.Signal[time.Time]) ui.Element {
	return win2000InputSurface(glassWhenActive(spaceInput(ui.TimeInput(tm)), glassInputAttrs()...))
}

func glassBadge[V ui.StringValue](text V) ui.Element {
	return ui.Badge(text)
}

func glassProgressBar[V ui.FloatValue](value V) ui.Element {
	return ui.ProgressBar(value)
}

// liquidGlassWindow 作为独立窗口的根包装：挂载当前窗口的主题并响应式读取
// 当前是否为玻璃主题；玻璃主题下套一层玻璃面板，其它主题原样渲染 content。
// 窗口底色沿用当前主题的 Background。
func journalBackgroundBox(content func()) ui.Element {
	box := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Draw(drawJournalBackground)
	box.Children(func() {
		ui.Effect(func() {
			_ = themeStyleSignal.Get()
			_ = themeSchemeSignal.Get()
			_ = reduceAnimationsSignal.Get()
			box.Repaint()
		})
		content()
	})
	return box
}

func liquidGlassWindow(content func()) {
	windowThemeEffect()
	ui.Show(glassActive, func() {
		journalBackgroundBox(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12))).Children(func() {
				ui.Column().
					Style(s.Of(s.Width(s.Fill), s.Height(s.Fill),
						s.Radius(func() float32 { return themeControlRadius(16) }), s.Overflow(s.Clip))).
					Material(glass.Glass{}).
					Children(content)
			})
		})
	}, func() {
		journalBackgroundBox(content)
	})
}
