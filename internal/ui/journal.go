// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"hash/fnv"
	"math"
	"time"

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

// journalSoftHover 用手账主题的半透明强调色晕染替换控件默认的
// SurfaceHover / SurfacePressed 纯色块；叠在格子纸或纸片底色上时仍能
// 透出下面的纹理，像马克笔轻轻扫过。
func journalSoftHover(el ui.Element) ui.Element {
	return journalWhenActive(el,
		s.Hover(
			s.Background(s.Palette.Accent.Alpha(0.14)),
			s.BorderColor(s.Palette.Accent.Alpha(0.45)),
		),
		s.Pressed(
			s.Background(s.Palette.Accent.Alpha(0.22)),
			s.BorderColor(s.Palette.Accent.Alpha(0.55)),
		),
	)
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

const (
	journalGridStep     float32 = 24
	journalAnimationFPS float32 = 30
	// 系统要求减少动态效果时停在这样一个成帧：花有开有谢、有流星划过。
	journalStaticTime = 2.6
)

// drawJournalBackground 绘制手账本格子页背景：带轻微抖动的方格线、装订孔、
// 页边线，以及循环播放的铅笔涂鸦（流星雨、逐朵生长凋谢的小花、轻轻晃动的
// 便利贴等）。挂在窗口根元素的 Draw 上，随窗口尺寸铺满；不是手账主题时
// 什么都不画。
func drawJournalBackground(p *ui.Painter, r ui.Rect) {
	if !journalThemeActivePeek() || r.W <= 0 || r.H <= 0 {
		return
	}
	t := journalClockSeconds(p.Now())
	animate := !p.ReduceMotion() && !reduceAnimationsSignal.Peek()
	if !animate {
		t = journalStaticTime
	}
	drawJournalGrid(p, r)
	drawJournalBinding(p, r)
	drawJournalDoodles(p, r, t, journalSkyIsNight())
	if animate {
		p.AnimationFrameRate(journalAnimationFPS)
	}
}

// journalSkyIsNight 报告当前帧实际生效的是日间还是夜间外观：设置固定
// 日/夜时由主题信号决定，跟随系统时由 mygo 选出的当前窗口主题决定。
// 只能在绘制或响应式上下文中调用。
func journalSkyIsNight() bool {
	return ui.Current().Theme().Dark
}

func journalClockSeconds(now time.Time) float64 {
	return float64(now.Unix()) + float64(now.Nanosecond())/1e9
}

func journalPhase(v float64) float64 {
	return v - math.Floor(v)
}

func journalRand(i int) float64 {
	x := uint32(i)*0x9e3779b1 + 0x7f4a7c15
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return float64(x%10000) / 10000
}

func journalClamp01(v float32) float32 {
	return max(0, min(1, v))
}

func journalEaseOutCubic(v float32) float32 {
	v = journalClamp01(v)
	inv := 1 - v
	return 1 - inv*inv*inv
}

func journalEaseInOut(v float32) float32 {
	v = journalClamp01(v)
	return v * v * (3 - 2*v)
}

func journalSmoothstep(a, b, v float32) float32 {
	if b <= a {
		return 0
	}
	return journalEaseInOut((v - a) / (b - a))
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

func drawJournalDoodles(p *ui.Painter, r ui.Rect, t float64, night bool) {
	compact := r.W < 520 || r.H < 380
	drawJournalCelestial(p, r, t, compact, night)
	drawJournalMeteorShower(p, r, t, compact)

	if !compact {
		// 右下偏上：被图钉钉住、随风轻晃的便利贴
		pinSway := 4.5 + float32(math.Sin(t*0.85+0.7))*3.2
		drawJournalStickyNote(p, r.X+r.W-108, r.Y+r.H-172, 58, 64, pinSway)
		// 右下角：慢慢转动的铅笔螺旋
		drawJournalSpiral(p,
			r.X+r.W-44, r.Y+r.H-54, 13,
			float32(math.Mod(t*12, 360)), s.Palette.Accent.Alpha(0.34))
	}

	drawJournalFlowers(p, r, t, compact)

	heartX := r.X + 182
	heartY := r.Y + r.H - 42
	heartSize := float32(8)
	if compact {
		heartX = r.X + 112
		heartY = r.Y + r.H - 30
		heartSize = 6.5
	}
	beat := 1 + 0.08*float32(math.Sin(t*2.4))
	bob := float32(math.Sin(t*1.5+0.8)) * 2.0
	heartRot := 8 + float32(math.Sin(t*1.1))*3.5
	drawJournalHeart(p, heartX, heartY+bob, heartSize*beat, heartRot, s.Palette.Accent)
}

// journalCelestialMetrics 返回页面右上角太阳/月亮 doodle 的圆心与半径，
// 放在工具栏与设置页签右侧的留白处；紧凑窗口按比例缩小并贴近右上角。
func journalCelestialMetrics(r ui.Rect, compact bool) (cx, cy, radius float32) {
	if compact {
		return r.X + r.W - 42, r.Y + 42, 11.5
	}
	return r.X + r.W - 78, r.Y + 92, 16
}

// drawJournalCelestial 在页面右上角画一枚手绘太阳或月亮：日间显示旋转
// 光芒的太阳，夜间显示轻轻摇晃、星星闪烁的月亮。
func drawJournalCelestial(p *ui.Painter, r ui.Rect, t float64, compact, night bool) {
	cx, cy, radius := journalCelestialMetrics(r, compact)
	p.Clip(r, 0, func() {
		if night {
			drawJournalMoon(p, cx, cy, radius, t)
		} else {
			drawJournalSun(p, cx, cy, radius, t)
		}
	})
}

func drawJournalSun(p *ui.Painter, cx, cy, radius float32, t float64) {
	if radius <= 0 {
		return
	}
	ink := s.Palette.Warning
	pulse := 1 + 0.045*float32(math.Sin(t*1.8))
	centerY := cy + float32(math.Sin(t*0.9))*radius*0.07
	p.Transform(ui.Rotation(float32(math.Mod(t*9, 360))).Around(cx, centerY), func() {
		for i := 0; i < 12; i++ {
			ang := float64(i) * 2 * math.Pi / 12
			cosA, sinA := float32(math.Cos(ang)), float32(math.Sin(ang))
			inner := radius * (1.36 + 0.05*float32(math.Sin(t*1.7+float64(i)*1.3)))
			outer := radius * (1.72 + 0.13*float32(math.Sin(t*2.3+float64(i)*0.85))) * pulse
			x0, y0 := cx+cosA*inner, centerY+sinA*inner
			x1, y1 := cx+cosA*outer, centerY+sinA*outer
			wob := float32(math.Sin(t*1.4+float64(i)*1.9)) * radius * 0.055
			var ray ui.Path
			ray.MoveTo(x0, y0).QuadTo((x0+x1)/2-sinA*wob, (y0+y1)/2+cosA*wob, x1, y1)
			p.StrokePath(&ray, 1.35, ink.Alpha(0.5))
		}
	})
	var disk ui.Path
	journalEllipsePath(&disk, cx, centerY, radius*pulse, radius*pulse*0.97)
	p.FillPath(&disk, ink.Alpha(0.15))
	p.StrokePath(&disk, 1.55, ink.Alpha(0.6))
	var outline ui.Path
	journalEllipsePath(&outline, cx+0.5, centerY-0.4, radius*pulse*0.985, radius*pulse*0.955)
	p.StrokePath(&outline, 0.95, ink.Alpha(0.3))
	drawJournalSpiral(p, cx, centerY, radius*0.42,
		float32(math.Mod(-t*14, 360)), s.Palette.Accent.Alpha(0.36))
}

func drawJournalMoon(p *ui.Painter, cx, cy, radius float32, t float64) {
	if radius <= 0 {
		return
	}
	ink := s.Palette.Warning
	centerY := cy + float32(math.Sin(t*0.95+0.4))*radius*0.09
	sway := float32(math.Sin(t*0.7+0.2)) * 9
	p.Transform(ui.Rotation(sway).Around(cx, centerY), func() {
		var halo ui.Path
		halo.Circle(cx, centerY, radius*1.08)
		halo.Dash(float32(math.Mod(t*4, 6.5)), 2.5, 4.0)
		p.StrokePath(&halo, 1.0, ink.Alpha(0.22))
		var crescent ui.Path
		journalCrescentPath(&crescent, cx, centerY, radius)
		p.FillPath(&crescent, ink.Alpha(0.15))
		p.StrokePath(&crescent, 1.55, ink.Alpha(0.6))
		var sketch ui.Path
		journalCrescentPath(&sketch, cx+0.4, centerY-0.3, radius*0.985)
		p.StrokePath(&sketch, 0.95, ink.Alpha(0.28))
		for _, crater := range []struct{ x, y, r float32 }{
			{-0.62, -0.2, 0.075},
			{-0.55, 0.34, 0.055},
		} {
			var dot ui.Path
			dot.Circle(cx+crater.x*radius, centerY+crater.y*radius, crater.r*radius)
			p.StrokePath(&dot, 1.0, ink.Alpha(0.36))
		}
	})
	for i, star := range []struct{ dx, dy, size, phase float64 }{
		{0.95, -0.95, 3.4, 0.2},
		{1.18, 0.12, 2.6, 1.6},
		{0.62, -1.28, 2.0, 2.7},
	} {
		twinkle := 0.5 + 0.5*math.Sin(t*2.5+star.phase)
		alpha := float32(0.22 + 0.55*twinkle)
		x := cx + float32(star.dx)*radius
		y := centerY + float32(star.dy)*radius + float32(math.Sin(t*1.2+star.phase))*1.5
		size := float32(star.size) * (0.72 + 0.34*float32(twinkle))
		rot := float32(math.Mod(t*26+float64(i)*110, 360))
		drawJournalSparkle(p, x, y, size, rot, ink.Alpha(alpha), ink.Alpha(0.26*alpha+0.08))
	}
}

func journalCrescentPath(path *ui.Path, cx, cy, radius float32) {
	r := radius
	path.MoveTo(cx+r*0.12, cy-r)
	path.CubeTo(cx-r*0.48, cy-r, cx-r, cy-r*0.55, cx-r, cy)
	path.CubeTo(cx-r, cy+r*0.55, cx-r*0.48, cy+r, cx+r*0.12, cy+r)
	path.CubeTo(cx-r*0.32, cy+r*0.68, cx-r*0.44, cy+r*0.34, cx-r*0.44, cy)
	path.CubeTo(cx-r*0.44, cy-r*0.34, cx-r*0.32, cy-r*0.68, cx+r*0.12, cy-r)
	path.Close()
}

// drawJournalMeteorShower 画一场循环流星雨：每颗流星从右上划向左下，拖出
// 逐渐变淡的铅笔尾迹，划过页面后休息片刻再出现。
func drawJournalMeteorShower(p *ui.Painter, r ui.Rect, t float64, compact bool) {
	count := 8
	if compact {
		count = 4
	}
	p.Clip(r, 0, func() {
		for i := 0; i < count; i++ {
			seed := i*11 + 1
			period := 5.2 + journalRand(seed)*4.2
			phase := journalRand(seed + 1)
			u := journalPhase(t/period + phase)
			const active = 0.72
			if u >= active {
				continue
			}
			v := u / active
			slope := 0.5 + journalRand(seed+2)*0.45
			norm := float32(1 / math.Sqrt(1+slope*slope))
			dx := -float32(slope) * norm
			dy := norm
			startX := r.X + r.W*(0.48+0.62*float32(journalRand(seed+3)))
			startY := r.Y - 26 - 24*float32(journalRand(seed+4))
			dist := (startX - r.X + 110) / -dx
			travel := float32(v) * dist
			hx := startX + dx*travel
			hy := startY + dy*travel
			tail := 54 + 66*float32(journalRand(seed+5))
			fade := float32(math.Sin(math.Pi * v))
			alpha := 0.35 + 0.65*fade
			col := s.Palette.Accent
			if i%2 == 1 {
				col = s.Palette.Warning
			}
			drawJournalMeteor(p, hx, hy, dx, dy, tail, col, alpha, t+float64(i))
		}
	})
}

func drawJournalMeteor(p *ui.Painter, hx, hy, dx, dy, tail float32, color s.Color, alpha float32, t float64) {
	const segments = 7
	for i := 0; i < segments; i++ {
		a := float32(i) / segments
		b := float32(i+1) / segments
		aa := alpha * (1 - a) * (1 - a) * 0.62
		if aa <= 0.01 {
			continue
		}
		x0, y0 := hx-dx*tail*a, hy-dy*tail*a
		x1, y1 := hx-dx*tail*b, hy-dy*tail*b
		var path ui.Path
		path.MoveTo(x0, y0)
		path.LineTo(x1, y1)
		p.StrokePath(&path, 2.1*(1-a*0.78), color.Alpha(aa))
	}
	rot := float32(math.Mod(t*70, 360))
	drawJournalSparkle(p, hx, hy, 4.4, rot,
		color.Alpha(0.82*alpha), s.Palette.Warning.Alpha(0.32*alpha))
}

// journalFlowerState 由周期相位产出小花当前阶段：抽茎、绽放、凋谢、
// 短暂休息后重新循环。
func journalFlowerState(u float64) (stem, bloom, wither, alpha float32) {
	u = journalPhase(u)
	switch {
	case u < 0.36:
		p := float32(u / 0.36)
		stem = journalEaseOutCubic(p / 0.72)
		bloom = journalEaseOutCubic((p - 0.18) / 0.82)
		return stem, bloom, 0, 1
	case u < 0.70:
		return 1, 1, 0, 1
	case u < 0.95:
		w := float32((u - 0.70) / 0.25)
		wither = journalEaseInOut(w)
		alpha = 1 - journalSmoothstep(0.45, 1, w)
		return 1, 1, wither, alpha
	default:
		return 0, 0, 0, 0
	}
}

func drawJournalFlowers(p *ui.Painter, r ui.Rect, t float64, compact bool) {
	count := 4
	startX := r.X + 42
	spacing := 30.0
	baseY := r.Y + r.H - 24
	if compact {
		count = 2
		startX = r.X + 30
		spacing = 27
		baseY = r.Y + r.H - 18
	}
	// 四朵花错开四分之一周期，一朵接着一朵从土里长出来、开放、凋谢。
	const period = 12.0
	for i := 0; i < count; i++ {
		phase := float64(i)*0.25 + 0.05
		stem, bloom, wither, alpha := journalFlowerState(t/period + phase)
		if alpha <= 0.01 {
			continue
		}
		x := startX + float32(i)*float32(spacing) + float32(math.Sin(float64(i)*2.1+t*0.3))*1.5
		height := float32(30 + (i%2)*7)
		radius := float32(6.6)
		if compact {
			height = float32(22 + (i%2)*5)
			radius = 5.2
		}
		sway := float32(math.Sin(t*1.25+float64(i)*1.6)) * 3.2
		petal := s.Palette.Accent
		center := s.Palette.Warning
		if i%2 == 1 {
			petal, center = s.Palette.Warning, s.Palette.Accent
		}
		drawJournalFlowerPlant(p, x, baseY, height, radius,
			stem, bloom, wither, alpha, sway, petal, center, t, i)
	}
}

func drawJournalFlowerPlant(p *ui.Painter, baseX, baseY, height, radius float32,
	stemGrow, bloom, wither, alpha, swayDeg float32,
	petal, center s.Color, t float64, index int) {
	if alpha <= 0.01 || stemGrow <= 0.01 {
		return
	}
	bend := float32(math.Sin(t*1.3+float64(index)*1.7)) * 3.2 * (0.25 + 0.75*bloom)
	topX := baseX + bend + wither*float32(math.Sin(float64(index)*2.3+1.1))*height*0.22
	topY := baseY - height*stemGrow*(1-0.08*wither) + wither*height*0.12

	var stem ui.Path
	stem.MoveTo(baseX, baseY)
	stem.QuadTo(baseX+bend*0.45, baseY-height*0.5*stemGrow, topX, topY)
	p.StrokePath(&stem, 1.35, s.Palette.Success.Alpha(0.45*alpha))

	if leafGrow := journalClamp01((stemGrow - 0.35) / 0.45); leafGrow > 0.05 {
		lx := baseX + (topX-baseX)*0.32
		ly := baseY - height*0.34*stemGrow
		ls := leafGrow * (1 - 0.2*wither) * (height / 32)
		if ls < 0.5 {
			ls = 0.5
		}
		var leaf ui.Path
		leaf.MoveTo(lx, ly)
		leaf.QuadTo(lx-6*ls, ly-1.2*ls, lx-5.2*ls, ly+4.6*ls)
		leaf.QuadTo(lx-2*ls, ly+5.2*ls, lx, ly)
		leaf.Close()
		p.FillPath(&leaf, s.Palette.Success.Alpha(0.16*alpha))
		p.StrokePath(&leaf, 1.2, s.Palette.Success.Alpha(0.46*alpha))
	}

	if bloom <= 0.01 {
		return
	}
	scale := bloom * (1 - 0.62*wither)
	if radius*scale <= 0.2 {
		return
	}
	headY := topY + wither*radius*0.55
	p.Transform(ui.Rotation(swayDeg+wither*46).Around(topX, headY), func() {
		for i := 0; i < 5; i++ {
			ang := float64(i)*2*math.Pi/5 - math.Pi/2
			petalScale := scale * (0.9 + 0.1*float32(math.Sin(t*1.8+float64(i)*1.7+float64(index))))
			px := topX + float32(math.Cos(ang))*radius*0.95*scale
			py := headY + float32(math.Sin(ang))*radius*0.95*scale
			var petalPath ui.Path
			petalPath.Circle(px, py, radius*0.58*petalScale)
			p.FillPath(&petalPath, petal.Alpha(0.13*alpha))
			p.StrokePath(&petalPath, 1.25, petal.Alpha(0.5*alpha))
		}
		var centerPath ui.Path
		centerPath.Circle(topX, headY, radius*0.34*scale)
		p.FillPath(&centerPath, center.Alpha(0.68*alpha))
		p.StrokePath(&centerPath, 1.1, center.Alpha(0.55*alpha))
	})

	// 凋谢时飘落一片花瓣。
	if wither > 0.12 && wither < 0.98 && alpha > 0.12 {
		fp := (wither - 0.12) / 0.86
		dir := float32(math.Sin(float64(index)*1.9 + 0.7))
		fx := topX + dir*(9+17*fp)
		fy := topY + radius*0.6 + height*0.58*fp
		drawJournalPetal(p, fx, fy, radius*0.48, radius*0.26, float32(24+150*fp*dir), petal, alpha*(1-fp))
	}
}

func drawJournalPetal(p *ui.Painter, cx, cy, rx, ry, rot float32, color s.Color, alpha float32) {
	if alpha <= 0.01 || rx <= 0 || ry <= 0 {
		return
	}
	p.Transform(ui.Rotation(rot).Around(cx, cy), func() {
		var path ui.Path
		journalEllipsePath(&path, cx, cy, rx, ry)
		p.FillPath(&path, color.Alpha(0.15*alpha))
		p.StrokePath(&path, 1.1, color.Alpha(0.46*alpha))
	})
}

func journalEllipsePath(path *ui.Path, cx, cy, rx, ry float32) {
	const k = 0.5522847498
	path.MoveTo(cx+rx, cy)
	path.CubeTo(cx+rx, cy+ry*k, cx+rx*k, cy+ry, cx, cy+ry)
	path.CubeTo(cx-rx*k, cy+ry, cx-rx, cy+ry*k, cx-rx, cy)
	path.CubeTo(cx-rx, cy-ry*k, cx-rx*k, cy-ry, cx, cy-ry)
	path.CubeTo(cx+rx*k, cy-ry, cx+rx, cy-ry*k, cx+rx, cy)
	path.Close()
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

func drawJournalStickyNote(p *ui.Painter, x, y, w, h, rot float32) {
	// 绕顶部图钉转动，像便签被钉在页面上轻轻晃。
	p.Transform(ui.Rotation(rot).Around(x+w/2, y+5), func() {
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
		pin.Circle(x+w/2, y+5, 2.2)
		p.FillPath(&pin, s.Palette.Accent.Alpha(0.62))
	})
}

func drawJournalSpiral(p *ui.Painter, cx, cy, radius, rot float32, color s.Color) {
	if radius <= 0 {
		return
	}
	p.Transform(ui.Rotation(rot).Around(cx, cy), func() {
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
	})
}
