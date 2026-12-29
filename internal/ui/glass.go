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
)

// glassOnSignal 是可响应式读取的玻璃开关；GlobalSettings.LiquidGlass 是
// 权威值，这里只让已经建好的元素在设置页切换开关时即时更新材质。
var glassOnSignal = ui.NewSignal(false)

func syncLiquidGlass(on bool) {
	if glassOnSignal.Peek() != on {
		glassOnSignal.Set(on)
	}
}

func glassActive() bool {
	_ = glassOnSignal.Get()
	return GlobalSettings.LiquidGlass
}

func glassActivePeek() bool {
	return GlobalSettings.LiquidGlass
}

func glassMaterial(clarity float32, interactive bool) ui.Material {
	if !glassActive() {
		return nil
	}
	return glass.Glass{Clarity: clarity, Interactive: interactive}
}

func glassMaterialTint(clarity float32, interactive bool, tint func() s.Color) ui.Material {
	if !glassActive() {
		return nil
	}
	return glass.Glass{Clarity: clarity, Interactive: interactive, Tint: tint()}
}

// liquidGlassEnabled 报告是否开启了实验性的 Liquid Glass 效果。
func liquidGlassEnabled() bool { return glassActivePeek() }

// applyGlass 给组件挂上随开关变化的玻璃材质；关闭时返回 nil 材质，
// 保持原有主题外观。
func applyGlass(el ui.Element, clarity float32, interactive bool) ui.Element {
	return el.MaterialFunc(func() ui.Material {
		return glassMaterial(clarity, interactive)
	})
}

func applyGlassTint(el ui.Element, clarity float32, interactive bool, tint func() s.Color) ui.Element {
	return el.MaterialFunc(func() ui.Material {
		return glassMaterialTint(clarity, interactive, tint)
	})
}

// applyGlassRadius 与 applyGlass 相同，并在开启时给元素一个圆角。
func applyGlassRadius(el ui.Element, clarity float32, interactive bool, radius float32) ui.Element {
	el.Style(s.Dynamic(func() s.Attr {
		if !glassActive() {
			return s.Of()
		}
		return s.Of(s.Radius(radius))
	}))
	return applyGlass(el, clarity, interactive)
}

func glassButton[V ui.StringValue](label V) ui.Element {
	return applyGlass(ui.Button(label), 0.2, true)
}

func glassPrimaryButton[V ui.StringValue](label V) ui.Element {
	return applyGlassTint(ui.PrimaryButton(label), 0.1, true, func() s.Color {
		return s.Palette.Accent
	})
}

func glassTextInput(value *ui.Signal[string]) *ui.TextInputElement {
	el := ui.TextInput(value)
	el.Element = applyGlass(el.Element, 0.15, false)
	return el
}

func glassTextArea(value *ui.Signal[string]) *ui.TextAreaElement {
	el := ui.TextArea(value)
	el.Element = applyGlass(el.Element, 0.15, false)
	return el
}

func glassSelect[V ui.ListValue[string]](selected *ui.Signal[string], options V) ui.Element {
	return applyGlass(ui.Select(selected, options), 0.2, true)
}

func glassTabs(selected *ui.Signal[int], labels ...string) *ui.ChoiceElement {
	ch := ui.Tabs(selected, labels...)
	ch.Element = applyGlass(ch.Element, 0.2, false)
	for i := range labels {
		item := ch.Choice(i)
		applyGlass(item, 0.15, true)
	}
	return ch
}

func glassSidebar(selected *ui.Signal[string], fn func()) ui.Element {
	return applyGlass(ui.Sidebar(selected, fn), 0.4, false)
}

func glassSidebarItemSelected[V ui.StringValue](selected *ui.Signal[string], id string, icon *ui.SVG, label V) ui.Element {
	el := ui.SidebarItem(id, icon, label)
	el.Style(s.Dynamic(func() s.Attr {
		if !glassActive() {
			return s.Of()
		}
		if selected.Get() == id {
			return s.Of(s.TextColor(s.Palette.AccentText))
		}
		return s.Of()
	}))
	el.MaterialFunc(func() ui.Material {
		if !glassActive() {
			return nil
		}
		if selected.Get() == id {
			return glass.Glass{Clarity: 0.1, Interactive: true, Tint: s.Palette.Accent}
		}
		return glass.Glass{Clarity: 0.5, Interactive: true}
	})
	return el
}

func glassCollapsible(label string, open *ui.Signal[bool], fn func()) ui.Element {
	el := ui.Collapsible(label, open, fn)
	return applyGlassRadius(el, 0.3, false, 10)
}

func glassSwitch(on *ui.Signal[bool], label string) ui.Element {
	st := s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true))
	if label == "" {
		st = s.Of(st, s.Width(36), s.Height(20))
	}
	el := ui.SwitchBase(on).Style(st).Label(label).FocusRing(false)
	el.Children(func() {
		track := ui.Box().Style(s.Width(36), s.Height(20), s.NoShrink(true), s.Radius(10))
		track.MaterialFunc(func() ui.Material {
			if !glassActive() {
				return nil
			}
			if on.Get() {
				return glass.Glass{Clarity: 0.05, Interactive: true, Tint: s.Palette.Accent}
			}
			return glass.Glass{Clarity: 0.3, Interactive: true, Tint: s.Palette.Text.Alpha(0.22)}
		})
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			t := p.Theme()
			pos := float32(0)
			if on.Peek() {
				pos = 1
			}
			if !glassActivePeek() {
				off := t.Resolve(t.Border).Mix(t.Resolve(t.Text), 0.15)
				p.Fill(r, off.Mix(t.Resolve(t.Accent), pos), r.H/2)
			}
			const in = 2
			d := r.H - 2*in
			knob := ui.Rect{X: r.X + in + pos*(r.W-r.H), Y: r.Y + in, W: d, H: d}
			p.Shadow(knob, d/2, 0, 1, 3, 0, s.RGBA(0, 0, 0, 0.25))
			p.Fill(knob, s.RGB(255, 255, 255), d/2)
		})
		ui.Effect(func() {
			on.Get()
			glassOnSignal.Get()
			track.Repaint()
		})
		if label != "" {
			ui.Text(label)
		}
	})
	return el
}

func glassCheckbox(checked *ui.Signal[bool], label string) ui.Element {
	el := ui.CheckboxBase(checked).
		Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorDefault), s.NoShrink(true)).
		Label(label)
	el.Group().FocusRing(false)
	el.Children(func() {
		box := ui.Box().Style(
			s.Width(16), s.Height(16), s.Radius(4), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.NoShrink(true),
			s.GroupHover(s.BorderColor(s.Palette.Accent)),
		)
		box.Style(s.Dynamic(func() s.Attr {
			if checked.Get() {
				return s.Of(
					s.Background(s.Palette.Accent),
					s.BorderColor(s.Transparent),
					s.GroupHover(s.BorderColor(s.Transparent)),
				)
			}
			return s.Of(
				s.Background(s.Palette.Background),
				s.BorderColor(s.Palette.BorderStrong),
				s.GroupHover(s.BorderColor(s.Palette.Accent)),
			)
		}))
		box.MaterialFunc(func() ui.Material {
			if !glassActive() {
				return nil
			}
			if checked.Get() {
				return glass.Glass{Clarity: 0.05, Interactive: true, Tint: s.Palette.Accent}
			}
			return glass.Glass{Clarity: 0.3, Interactive: true, Tint: s.Palette.Text.Alpha(0.22)}
		})
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if checked.Peek() {
				ink := p.Theme().AccentText
				var path ui.Path
				path.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.52).LineTo(r.X+r.W*0.42, r.Y+r.H*0.71).LineTo(r.X+r.W*0.78, r.Y+r.H*0.31)
				p.StrokePath(&path, 2, ink)
			}
		})
		ui.Effect(func() {
			checked.Get()
			glassOnSignal.Get()
			box.Repaint()
		})
		if label != "" {
			ui.Text(label)
		}
	})
	return el
}

func glassDateInput(date *ui.Signal[time.Time]) ui.Element {
	return applyGlass(ui.DateInput(date), 0.2, false)
}

func glassTimeInput(tm *ui.Signal[time.Time]) ui.Element {
	return applyGlass(ui.TimeInput(tm), 0.2, false)
}

func glassBadge[V ui.StringValue](text V) ui.Element {
	return applyGlass(ui.Badge(text), 0.1, false)
}

func glassProgressBar[V ui.FloatValue](value V) ui.Element {
	return applyGlass(ui.ProgressBar(value), 0.1, false)
}

// liquidGlassWindow 在开启 Liquid Glass 时给独立窗口套上玻璃面板；
// 窗口底色沿用主题默认背景，关闭时原样渲染 content。
func liquidGlassWindow(content func()) {
	if !glassActivePeek() {
		content()
		return
	}
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8))).Children(func() {
			ui.Column().
				Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(16), s.Overflow(s.Clip))).
				Material(glass.Glass{}).
				Children(content)
		})
	})
}
