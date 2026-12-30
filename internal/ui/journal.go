// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"hash/fnv"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
)

// journalThemeActive 报告当前是否使用手账主题；在响应式上下文中读取会
// 订阅主题样式信号。与玻璃主题的 glassThemeActive 对应。
func journalThemeActive() bool {
	return api.NormalizeTheme(themeStyleSignal.Get()) == api.ThemeJournal
}

// journalThemeActivePeek 是非响应式快照，供绘制回调使用。
func journalThemeActivePeek() bool {
	return currentThemeStyle() == api.ThemeJournal
}

// journalWhenActive 只在手账主题下附加样式，其它主题保持原生外观不变。
func journalWhenActive(el ui.Element, attrs ...s.Attr) ui.Element {
	return el.Style(s.Dynamic(func() s.Attr {
		if !journalThemeActive() {
			return s.Of()
		}
		return s.Of(attrs...)
	}))
}

// journalTiltFor 由种子文本确定性地派生一个手账式歪斜：小角度旋转 +
// 小幅水平/垂直错位。同一个任务、按钮在每帧保持同样的歪法，不会抖动。
func journalTiltFor(seed string, maxDeg, maxShift float32) (deg, dx, dy float32) {
	if seed == "" {
		seed = "letgo-journal"
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	v := h.Sum32()
	mix := func(x uint32) uint32 {
		x ^= x >> 16
		x *= 0x7feb352d
		x ^= x >> 15
		x *= 0x846ca68b
		x ^= x >> 16
		return x
	}
	unit := func(x uint32) float32 {
		return float32(x%2001)/1000 - 1
	}
	round1 := func(f float32) float32 {
		return float32(math.Round(float64(f)*10)) / 10
	}
	deg = round1(unit(mix(v)) * maxDeg)
	if maxDeg > 0 && deg == 0 {
		deg = 0.1
	}
	dx = round1(unit(mix(v^0x9e3779b9)) * maxShift)
	dy = round1(unit(mix(v^0x85ebca6b)) * maxShift * 0.55)
	return deg, dx, dy
}

// journalTiltByText 给元素套上手账主题专属的微歪斜与错位；切到其它主题
// 时自动恢复端正。
func journalTiltByText(el ui.Element, seed string, maxDeg, maxShift float32) ui.Element {
	deg, dx, dy := journalTiltFor(seed, maxDeg, maxShift)
	return journalWhenActive(el, s.Rotate(deg), s.Translate(dx, dy))
}

const journalGridStep float32 = 24

// drawJournalBackground 绘制手账本格子页背景：带轻微抖动的方格线、装订孔、
// 页边线，以及角落和空白处的铅笔涂鸦。挂在窗口根元素的 Draw 上，随窗口
// 尺寸铺满；不是手账主题时什么都不画。
func drawJournalBackground(p *ui.Painter, r ui.Rect) {
	if !journalThemeActivePeek() || r.W <= 0 || r.H <= 0 {
		return
	}
	drawJournalGrid(p, r)
	drawJournalBinding(p, r)
	drawJournalDoodles(p, r)
}

func drawJournalGrid(p *ui.Painter, r ui.Rect) {
	minor := s.Palette.BorderStrong.Alpha(0.26)
	major := s.Palette.BorderStrong.Alpha(0.46)
	for i, x := 0, r.X+journalGridStep; x < r.X+r.W; i, x = i+1, x+journalGridStep {
		c, w := minor, float32(1)
		if i%4 == 0 {
			c, w = major, 1.2
		}
		drawJournalWobblyLine(p, true, x, r.Y, r.Y+r.H, i, c, w)
	}
	for i, y := 0, r.Y+journalGridStep; y < r.Y+r.H; i, y = i+1, y+journalGridStep {
		c, w := minor, float32(1)
		if i%4 == 0 {
			c, w = major, 1.2
		}
		drawJournalWobblyLine(p, false, y, r.X, r.X+r.W, i+17, c, w)
	}
}

func drawJournalWobblyLine(p *ui.Painter, vertical bool, fixed, from, to float32, seed int, c s.Color, width float32) {
	if to <= from {
		return
	}
	const segment float32 = 72
	n := int(math.Ceil(float64((to - from) / segment)))
	if n < 1 {
		n = 1
	}
	var path ui.Path
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		pos := from + (to-from)*t
		x, y := pos, fixed
		if vertical {
			x, y = fixed, pos
		}
		if i > 0 && i < n {
			off := float32(math.Sin(float64(seed)*1.7+float64(i)*2.3)) * 0.42
			if vertical {
				x += off
			} else {
				y += off
			}
		}
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	p.StrokePath(&path, width, c)
}

func drawJournalBinding(p *ui.Painter, r ui.Rect) {
	// 左侧装订孔：用纸面色盖掉格线再描一圈，像打孔留下的白边。
	holeX := r.X + 11
	if holeX < r.X+2 {
		holeX = r.X + 2
	}
	for y := r.Y + 34; y < r.Y+r.H-18; y += 64 {
		var circle ui.Path
		circle.Circle(holeX, y, 3.4)
		p.FillPath(&circle, s.Palette.Background)
		p.StrokePath(&circle, 1.1, s.Palette.BorderStrong.Alpha(0.5))
	}
	// 页边红色竖线，手账本常见的 margin。
	drawJournalWobblyLine(p, true, r.X+24, r.Y, r.Y+r.H, 91, s.Palette.Accent.Alpha(0.2), 1.1)
}

func drawJournalDoodles(p *ui.Painter, r ui.Rect) {
	compact := r.W < 520 || r.H < 380
	if !compact {
		// 右上角：两颗歪着的闪光星
		drawJournalSparkle(p,
			r.X+r.W-56, r.Y+48, 10,
			-9, s.Palette.Accent.Alpha(0.5), s.Palette.Warning.Alpha(0.16))
		drawJournalSparkle(p,
			r.X+r.W-31, r.Y+76, 5.5,
			14, s.Palette.Warning.Alpha(0.55), s.Palette.Warning.Alpha(0.14))
		// 右下偏上：一张被钉住的便利贴
		drawJournalStickyNote(p,
			r.X+r.W-108, r.Y+r.H-172, 58, 64, 4.5)
		// 右下角：铅笔螺旋
		drawJournalSpiral(p, r.X+r.W-44, r.Y+r.H-54, 13, s.Palette.Accent.Alpha(0.34))
		// 中下方：一颗小星
		drawJournalSparkle(p,
			r.X+r.W*0.52, r.Y+r.H-34, 5,
			12, s.Palette.Success.Alpha(0.45), s.Palette.Success.Alpha(0.12))
	}
	// 左下角：小花与爱心
	drawJournalFlower(p,
		r.X+68, r.Y+r.H-82, 7.5, -12,
		s.Palette.Accent, s.Palette.Warning)
	drawJournalHeart(p,
		r.X+112, r.Y+r.H-42, 8,
		8, s.Palette.Accent)
	if compact {
		drawJournalSparkle(p,
			r.X+r.W-34, r.Y+34, 7,
			-8, s.Palette.Accent.Alpha(0.45), s.Palette.Warning.Alpha(0.14))
	}
}

func drawJournalSparkle(p *ui.Painter, cx, cy, size, rot float32, stroke, fill s.Color) {
	if size <= 0 {
		return
	}
	p.Transform(ui.Rotation(rot).Around(cx, cy), func() {
		var path ui.Path
		path.MoveTo(cx, cy-size)
		path.QuadTo(cx+size*0.16, cy-size*0.16, cx+size, cy)
		path.QuadTo(cx+size*0.16, cy+size*0.16, cx, cy+size)
		path.QuadTo(cx-size*0.16, cy+size*0.16, cx-size, cy)
		path.QuadTo(cx-size*0.16, cy-size*0.16, cx, cy-size)
		path.Close()
		p.FillPath(&path, fill)
		p.StrokePath(&path, 1.35, stroke)
	})
}

func drawJournalHeart(p *ui.Painter, cx, cy, size, rot float32, color s.Color) {
	if size <= 0 {
		return
	}
	p.Transform(ui.Rotation(rot).Around(cx, cy), func() {
		var path ui.Path
		path.MoveTo(cx, cy+size*0.86)
		path.CubeTo(cx-size*1.22, cy-size*0.06, cx-size*0.58, cy-size*1.04, cx, cy-size*0.34)
		path.CubeTo(cx+size*0.58, cy-size*1.04, cx+size*1.22, cy-size*0.06, cx, cy+size*0.86)
		path.Close()
		p.FillPath(&path, color.Alpha(0.13))
		p.StrokePath(&path, 1.45, color.Alpha(0.48))
	})
}

func drawJournalFlower(p *ui.Painter, cx, cy, radius, rot float32, petal, center s.Color) {
	if radius <= 0 {
		return
	}
	// 花茎与叶子
	var stem ui.Path
	stem.MoveTo(cx, cy+radius*0.9)
	stem.QuadTo(cx-3, cy+radius*2.2, cx+2, cy+radius*3.6)
	p.StrokePath(&stem, 1.3, s.Palette.Success.Alpha(0.45))

	var leaf ui.Path
	leaf.MoveTo(cx-0.5, cy+radius*2.3)
	leaf.QuadTo(cx-radius*1.1, cy+radius*1.9, cx-radius*0.95, cy+radius*2.8)
	leaf.QuadTo(cx-radius*0.45, cy+radius*3.0, cx-0.5, cy+radius*2.3)
	leaf.Close()
	p.FillPath(&leaf, s.Palette.Success.Alpha(0.16))
	p.StrokePath(&leaf, 1.2, s.Palette.Success.Alpha(0.46))

	p.Transform(ui.Rotation(rot).Around(cx, cy), func() {
		for i := 0; i < 5; i++ {
			ang := float64(i)*2*math.Pi/5 - math.Pi/2
			px := cx + float32(math.Cos(ang))*radius*0.95
			py := cy + float32(math.Sin(ang))*radius*0.95
			var petalPath ui.Path
			petalPath.Circle(px, py, radius*0.58)
			p.FillPath(&petalPath, petal.Alpha(0.13))
			p.StrokePath(&petalPath, 1.25, petal.Alpha(0.5))
		}
		var centerPath ui.Path
		centerPath.Circle(cx, cy, radius*0.34)
		p.FillPath(&centerPath, center.Alpha(0.68))
		p.StrokePath(&centerPath, 1.1, center.Alpha(0.55))
	})
}

func drawJournalStickyNote(p *ui.Painter, x, y, w, h, rot float32) {
	cx, cy := x+w/2, y+h/2
	p.Transform(ui.Rotation(rot).Around(cx, cy), func() {
		rect := ui.Rect{X: x, Y: y, W: w, H: h}
		p.Fill(rect, s.Palette.Warning.Alpha(0.13), 4)
		p.Border(rect, s.Palette.Warning.Alpha(0.38), 1.3, 4)
		// 右下角折角
		var fold ui.Path
		fold.MoveTo(x+w-15, y+h)
		fold.LineTo(x+w-14.5, y+h-15)
		fold.LineTo(x+w, y+h-14.5)
		fold.Close()
		p.FillPath(&fold, s.Palette.Warning.Alpha(0.2))
		p.StrokePath(&fold, 1.1, s.Palette.Warning.Alpha(0.4))
		// 三条手写横线
		for i := 0; i < 3; i++ {
			ly := y + 17 + float32(i)*11
			var line ui.Path
			line.MoveTo(x+8, ly)
			line.QuadTo(x+w*0.5, ly-1.1, x+w-9, ly+0.4)
			p.StrokePath(&line, 1.1, s.Palette.TextMuted.Alpha(0.2))
		}
		// 顶部图钉
		var pin ui.Path
		pin.Circle(cx, y+5, 2.2)
		p.FillPath(&pin, s.Palette.Accent.Alpha(0.62))
	})
}

func drawJournalSpiral(p *ui.Painter, cx, cy, radius float32, color s.Color) {
	if radius <= 0 {
		return
	}
	const turns = 2.3
	const steps = 56
	var path ui.Path
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		ang := float64(t) * turns * 2 * math.Pi
		rad := radius * (0.12 + 0.88*t)
		x := cx + float32(math.Cos(ang))*rad
		y := cy + float32(math.Sin(ang))*rad*0.86
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	p.StrokePath(&path, 1.35, color)
}
