// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"image"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/internal/store"
	"letgo/locales"
)

// TestJournalThemeIconsSwitchWithTheme 锁定手账主题会把手绘 SVG 图标接上，
// 其它主题继续用 Lucide 默认图标。
func TestJournalThemeIconsSwitchWithTheme(t *testing.T) {
	themeTestReset(t)
	icons := map[string]themeIcon{
		"play":     iconPlay,
		"pause":    iconPause,
		"trash":    iconTrash,
		"info":     iconInfo,
		"folder":   iconFolder,
		"file":     iconFile,
		"download": iconDownload,
		"replay":   iconReplay,
		"plus":     iconPlus,
		"settings": iconSettings,
		"back":     iconBack,
		"close":    iconClose,
	}
	for name, icon := range icons {
		if icon.normal == nil || icon.journal == nil {
			t.Fatalf("%s: missing normal or journal icon", name)
		}
		if icon.normal == icon.journal {
			t.Fatalf("%s: journal icon should differ from the default Lucide icon", name)
		}
	}

	themeTestSetTheme(t, api.ThemeJournal, api.ColorSchemeLight)
	if got := iconPlay.get(); got != iconPlay.journal {
		t.Fatalf("journal theme picked the wrong play icon")
	}
	themeTestSetTheme(t, api.ThemeDefault, api.ColorSchemeLight)
	if got := iconPlay.get(); got != iconPlay.normal {
		t.Fatalf("default theme picked the wrong play icon")
	}
}

func TestJournalTiltForIsDeterministicAndBounded(t *testing.T) {
	deg1, dx1, dy1 := journalTiltFor("row:alpha", 2.4, 1.5)
	deg2, dx2, dy2 := journalTiltFor("row:alpha", 2.4, 1.5)
	if deg1 != deg2 || dx1 != dx2 || dy1 != dy2 {
		t.Fatalf("journalTiltFor is not deterministic: (%v,%v,%v) vs (%v,%v,%v)", deg1, dx1, dy1, deg2, dx2, dy2)
	}
	if deg1 == 0 || math.Abs(float64(deg1)) > 2.4 {
		t.Fatalf("tilt degree %v out of bounds or zero", deg1)
	}
	if math.Abs(float64(dx1)) > 1.5 || math.Abs(float64(dy1)) > 0.9 {
		t.Fatalf("tilt shift out of bounds: dx=%v dy=%v", dx1, dy1)
	}
	deg3, dx3, dy3 := journalTiltFor("row:beta", 2.4, 1.5)
	if deg3 == deg1 && dx3 == dx1 && dy3 == dy1 {
		t.Fatal("different seeds produced identical tilt")
	}
	if deg, dx, dy := journalTiltFor("zero", 0, 0); deg != 0 || dx != 0 || dy != 0 {
		t.Fatalf("zero bounds should give zero tilt, got (%v,%v,%v)", deg, dx, dy)
	}
}

func countPixelsNot(t *testing.T, img *image.RGBA, bg [4]uint8) int {
	t.Helper()
	n := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, b, a := img.RGBAAt(x, y).RGBA()
			if uint8(r>>8) != bg[0] || uint8(g>>8) != bg[1] || uint8(b>>8) != bg[2] || uint8(a>>8) != bg[3] {
				n++
			}
		}
	}
	return n
}

// TestJournalBackgroundPatternRenders 锁定手账主题背景会画格子与涂鸦，且
// 只在手账主题生效（其它主题保持纯色底）。
func TestJournalBackgroundPatternRenders(t *testing.T) {
	themeTestReset(t)
	render := func(theme api.Theme, scheme api.ColorScheme, w, h float32) *image.RGBA {
		themeTestSetTheme(t, theme, scheme)
		tt := ui.NewTester(func() {
			windowThemeEffect()
			ui.Box().
				Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))).
				Draw(drawJournalBackground).
				Children(func() {})
		}, w, h)
		tt.Frame()
		return tt.Image()
	}

	light := render(api.ThemeJournal, api.ColorSchemeLight, 420, 320)
	if n := countPixelsNot(t, light, [4]uint8{0xf3, 0xea, 0xd7, 0xff}); n < 3000 {
		t.Fatalf("journal light background only changed %d pixels; expected grid and doodles", n)
	}
	dark := render(api.ThemeJournal, api.ColorSchemeDark, 420, 320)
	if n := countPixelsNot(t, dark, [4]uint8{0x1f, 0x1a, 0x15, 0xff}); n < 3000 {
		t.Fatalf("journal dark background only changed %d pixels; expected grid and doodles", n)
	}
	// 小对话框走紧凑涂鸦分支也不能越界或空白。
	compact := render(api.ThemeJournal, api.ColorSchemeLight, 360, 260)
	if n := countPixelsNot(t, compact, [4]uint8{0xf3, 0xea, 0xd7, 0xff}); n < 1500 {
		t.Fatalf("compact journal background changed only %d pixels", n)
	}
	plain := render(api.ThemeDefault, api.ColorSchemeLight, 420, 320)
	if n := countPixelsNot(t, plain, [4]uint8{0xff, 0xff, 0xff, 0xff}); n != 0 {
		t.Fatalf("non-journal theme drew %d background pattern pixels", n)
	}
}

// TestJournalThemeMainAndDialogRender 覆盖主窗口、设置页与独立对话框在手账
// 主题下的渲染路径（含背景绘制与图标切换）。
func TestJournalThemeMainAndDialogRender(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	for _, scheme := range []api.ColorScheme{api.ColorSchemeLight, api.ColorSchemeDark} {
		t.Run(string(scheme), func(t *testing.T) {
			themeTestSetTheme(t, api.ThemeJournal, scheme)

			m := newShellOnlyMainWindow(t)
			tt := ui.NewTester(func() { m.view() }, 1000, 640)
			tt.Frame()
			for _, label := range []string{
				locales.MainToolbarNew(),
				locales.MainToolbarSettings(),
				locales.MainFilterAll(),
			} {
				if _, ok := tt.Find(label); !ok {
					t.Errorf("journal theme main view is missing %q", label)
				}
			}
			if len(tt.Image().Pix) == 0 {
				t.Fatal("journal theme main view rendered an empty image")
			}

			ttSettings := ui.NewTester(func() { m.view() }, 1000, 640)
			m.settingsPage.Set(true)
			ttSettings.Frame()
			if !ttSettings.HasText(locales.SettingsHeaderTitle()) {
				t.Fatalf("journal theme settings page missing header; texts = %q", ttSettings.Texts())
			}
			m.settingsPage.Set(false)

			ttDialog := ui.NewTester(func() {
				liquidGlassWindow(func() {
					ui.Text("Inside journal dialog")
				})
			}, 460, 320)
			ttDialog.Frame()
			if !ttDialog.HasText("Inside journal dialog") {
				t.Fatalf("journal dialog content missing; texts = %q", ttDialog.Texts())
			}
			if len(ttDialog.Image().Pix) == 0 {
				t.Fatal("journal dialog rendered an empty image")
			}
		})
	}
}

// TestJournalTiltOnlyInJournalTheme 锁定歪斜样式只在手账主题下施加：
// 同一块色块在手账主题下会旋转出更大的包围盒，默认主题下保持端正。
func TestJournalTiltOnlyInJournalTheme(t *testing.T) {
	themeTestReset(t)
	seed := ""
	for i := 0; i < 100; i++ {
		cand := "tilt-visual-" + string(rune('a'+i))
		deg, _, _ := journalTiltFor(cand, 12, 0)
		if math.Abs(float64(deg)) > 7 {
			seed = cand
			break
		}
	}
	if seed == "" {
		t.Fatal("could not find a seed with a visible tilt")
	}

	bbox := func(theme api.Theme) (minY, maxY int) {
		themeTestSetTheme(t, theme, api.ColorSchemeLight)
		tt := ui.NewTester(func() {
			windowThemeEffect()
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")))).Children(func() {
				box := ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Left(40), s.Top(40),
					s.Width(80), s.Height(14), s.Background(s.Hex("#ff0000")),
				))
				journalTiltByText(box, seed, 12, 0)
			})
		}, 180, 120)
		tt.Frame()
		img := tt.Image()
		minY, maxY = -1, -1
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				c := img.RGBAAt(x, y)
				if c.R > 180 && c.G < 100 && c.B < 100 {
					if minY == -1 {
						minY = y
					}
					maxY = y
				}
			}
		}
		return minY, maxY
	}

	plainMin, plainMax := bbox(api.ThemeDefault)
	journalMin, journalMax := bbox(api.ThemeJournal)
	if plainMin < 0 || journalMin < 0 {
		t.Fatalf("colored box not rendered: plain=(%d,%d) journal=(%d,%d)", plainMin, plainMax, journalMin, journalMax)
	}
	plainH := plainMax - plainMin + 1
	journalH := journalMax - journalMin + 1
	if plainH != 14 {
		t.Fatalf("default theme box height = %d, want unrotated 14", plainH)
	}
	if journalH <= plainH+3 {
		t.Fatalf("journal theme box height = %d, want visibly rotated (> %d)", journalH, plainH+3)
	}
}

// TestJournalFlowerStateCycle 锁定小花阶段：抽茎 → 绽放 → 凋谢淡出 → 休息，
// 四个阶段按周期循环。
func TestJournalFlowerStateCycle(t *testing.T) {
	stem, bloom, wither, alpha := journalFlowerState(0.02)
	if stem <= 0 || bloom != 0 || wither != 0 || alpha != 1 {
		t.Fatalf("sprouting state = (%v,%v,%v,%v), want stem>0 bloom=0 alpha=1", stem, bloom, wither, alpha)
	}
	stem, bloom, wither, alpha = journalFlowerState(0.20)
	if stem <= 0.5 || bloom <= 0 || bloom >= 1 || wither != 0 || alpha != 1 {
		t.Fatalf("growing state = (%v,%v,%v,%v), want partial stem and bloom", stem, bloom, wither, alpha)
	}
	stem, bloom, wither, alpha = journalFlowerState(0.50)
	if stem != 1 || bloom != 1 || wither != 0 || alpha != 1 {
		t.Fatalf("bloom state = (%v,%v,%v,%v), want full bloom", stem, bloom, wither, alpha)
	}
	stem, bloom, wither, alpha = journalFlowerState(0.85)
	if stem != 1 || bloom != 1 || wither <= 0 || wither >= 1 || alpha <= 0 || alpha >= 1 {
		t.Fatalf("withering state = (%v,%v,%v,%v), want fading with wither in (0,1)", stem, bloom, wither, alpha)
	}
	stem, bloom, wither, alpha = journalFlowerState(0.97)
	if stem != 0 || bloom != 0 || wither != 0 || alpha != 0 {
		t.Fatalf("rest state = (%v,%v,%v,%v), want hidden", stem, bloom, wither, alpha)
	}
	s1, b1, w1, a1 := journalFlowerState(0.50)
	s2, b2, w2, a2 := journalFlowerState(1.50)
	if s1 != s2 || b1 != b2 || w1 != w2 || a1 != a2 {
		t.Fatalf("flower state is not periodic: (%v,%v,%v,%v) vs (%v,%v,%v,%v)", s1, b1, w1, a1, s2, b2, w2, a2)
	}
}

func cloneRGBA(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}

func countDifferentPixels(a, b *image.RGBA) int {
	if a.Bounds() != b.Bounds() {
		return a.Bounds().Dx()*a.Bounds().Dy() + b.Bounds().Dx()*b.Bounds().Dy()
	}
	n := 0
	for i := 0; i < len(a.Pix) && i < len(b.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] || a.Pix[i+3] != b.Pix[i+3] {
			n++
		}
	}
	return n
}

// TestJournalBackgroundAnimates 锁定背景涂鸦会随时间连续变化（流星移动、
// 花开花谢），而系统要求减少动态效果时停在静态成帧。
func TestJournalBackgroundAnimates(t *testing.T) {
	themeTestReset(t)
	themeTestSetTheme(t, api.ThemeJournal, api.ColorSchemeLight)
	makeView := func() func() {
		return func() {
			windowThemeEffect()
			box := ui.Box().
				Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))).
				Draw(drawJournalBackground)
			box.Children(func() {
				ui.Effect(func() {
					_ = themeStyleSignal.Get()
					_ = themeSchemeSignal.Get()
					_ = reduceAnimationsSignal.Get()
					box.Repaint()
				})
			})
		}
	}

	tt := ui.NewTester(makeView(), 420, 320)
	tt.Frame()
	first := cloneRGBA(tt.Image())
	tt.Advance(350 * time.Millisecond)
	second := cloneRGBA(tt.Image())
	if n := countDifferentPixels(first, second); n < 200 {
		t.Fatalf("journal background animation changed only %d pixels over 350ms", n)
	}

	static := ui.NewTesterWith(makeView(), 420, 320, ui.TesterOptions{ReduceMotion: true})
	static.Frame()
	s1 := cloneRGBA(static.Image())
	static.Advance(350 * time.Millisecond)
	s2 := cloneRGBA(static.Image())
	if n := countDifferentPixels(s1, s2); n != 0 {
		t.Fatalf("reduce-motion journal background changed %d pixels; want a still frame", n)
	}

	// 设置里的「减弱动画效果」同样会让背景停在静态成帧，关掉后恢复动画。
	syncReduceAnimations(true)
	t.Cleanup(func() { syncReduceAnimations(false) })
	frozen := ui.NewTester(makeView(), 420, 320)
	frozen.Frame()
	f1 := cloneRGBA(frozen.Image())
	frozen.Advance(350 * time.Millisecond)
	f2 := cloneRGBA(frozen.Image())
	if n := countDifferentPixels(f1, f2); n != 0 {
		t.Fatalf("journal reduce-animations setting changed %d pixels; want a still frame", n)
	}
	syncReduceAnimations(false)
	frozen.Frame()
	r1 := cloneRGBA(frozen.Image())
	frozen.Advance(350 * time.Millisecond)
	r2 := cloneRGBA(frozen.Image())
	if n := countDifferentPixels(r1, r2); n < 200 {
		t.Fatalf("turning reduce-animations off only changed %d pixels; animation should resume", n)
	}
}

// TestJournalCelestialFollowsDayNight 锁定左上角涂鸦会随实际生效的日夜
// 外观切换：固定日间为太阳、固定夜间为月亮，跟随系统时响应系统深浅色。
func TestJournalCelestialFollowsDayNight(t *testing.T) {
	themeTestReset(t)
	renderNight := func(scheme api.ColorScheme, systemDark *bool) bool {
		themeTestSetTheme(t, api.ThemeJournal, scheme)
		var night bool
		tt := ui.NewTester(func() {
			windowThemeEffect()
			box := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)))
			box.Draw(func(p *ui.Painter, r ui.Rect) {
				night = journalSkyIsNight()
				drawJournalCelestial(p, r, journalStaticTime, false, night)
			})
		}, 240, 160)
		if systemDark != nil {
			tt.SetDark(*systemDark)
		}
		tt.Frame()
		return night
	}
	if renderNight(api.ColorSchemeLight, nil) {
		t.Fatal("light journal theme reported night; want sun")
	}
	if !renderNight(api.ColorSchemeDark, nil) {
		t.Fatal("dark journal theme reported day; want moon")
	}
	lightSystem, darkSystem := false, true
	if renderNight(api.ColorSchemeSystem, &lightSystem) {
		t.Fatal("system light journal theme reported night; want sun")
	}
	if !renderNight(api.ColorSchemeSystem, &darkSystem) {
		t.Fatal("system dark journal theme reported day; want moon")
	}
}

// TestJournalSunAndMoonAnimate 锁定太阳和月亮涂鸦本身会随时间播放动画，
// 而不是只随背景里的流星与花朵变化。
func TestJournalSunAndMoonAnimate(t *testing.T) {
	themeTestReset(t)
	type drawFn func(*ui.Painter, float32, float32, float32, float64)
	cases := []struct {
		name   string
		scheme api.ColorScheme
		draw   drawFn
		bg     [4]uint8
	}{
		{"sun", api.ColorSchemeLight, drawJournalSun, [4]uint8{0xf3, 0xea, 0xd7, 0xff}},
		{"moon", api.ColorSchemeDark, drawJournalMoon, [4]uint8{0x1f, 0x1a, 0x15, 0xff}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			themeTestSetTheme(t, api.ThemeJournal, tc.scheme)
			tt := ui.NewTester(func() {
				windowThemeEffect()
				ui.Box().
					Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))).
					Draw(func(p *ui.Painter, r ui.Rect) {
						tc.draw(p, r.W/2, r.H/2, 24, journalClockSeconds(p.Now()))
						p.AnimationFrameRate(30)
					})
			}, 180, 140)
			tt.Frame()
			first := cloneRGBA(tt.Image())
			if n := countPixelsNot(t, first, tc.bg); n < 150 {
				t.Fatalf("%s doodle only drew %d pixels", tc.name, n)
			}
			tt.Advance(350 * time.Millisecond)
			second := cloneRGBA(tt.Image())
			if n := countDifferentPixels(first, second); n < 40 {
				t.Fatalf("%s doodle animation changed only %d pixels over 350ms", tc.name, n)
			}
		})
	}
}

// TestJournalReduceAnimationsOptionOnlyForDynamicTheme 锁定「外观 → 减弱动画
// 效果」只在带动态背景的主题（手账）下出现，并可切换、持久化。
func TestJournalReduceAnimationsOptionOnlyForDynamicTheme(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	themeTestSetTheme(t, api.ThemeDefault, api.ColorSchemeSystem)
	svc := &recordingSvc{}

	tt := ui.NewTester(func() { buildSettingsContent(svc, nil, nil, nil) }, 1000, 1400)
	tt.Frame()
	if err := tt.Click(locales.SettingsTabAppearance()); err != nil {
		t.Fatalf("click appearance tab: %v", err)
	}
	tt.Frame()
	if tt.HasText(locales.SettingsLabelReduceAnimations()) {
		t.Fatal("default theme should not show the reduce-animations option")
	}

	// 切到手账主题后出现开关。
	if err := tt.Click(locales.SettingsThemeDefault()); err != nil {
		t.Fatalf("open theme select: %v", err)
	}
	if err := tt.Click(locales.SettingsThemeJournal()); err != nil {
		t.Fatalf("choose journal theme: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText(locales.SettingsLabelReduceAnimations()) {
		t.Fatalf("journal theme is missing %q", locales.SettingsLabelReduceAnimations())
	}
	if !tt.HasText(locales.SettingsReduceAnimationsDesc()) {
		t.Fatalf("journal theme is missing description %q", locales.SettingsReduceAnimationsDesc())
	}
	info, ok := tt.AccessByRole(ui.RoleSwitch, locales.SettingsLabelReduceAnimations())
	if !ok || info.Checked {
		t.Fatalf("reduce-animations switch = %+v, ok=%v; want present and unchecked", info, ok)
	}

	beforeSave := svc.saved.Load()
	if err := tt.Click(locales.SettingsLabelReduceAnimations()); err != nil {
		t.Fatalf("click reduce-animations switch: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !GlobalSettings.ReduceAnimations {
		t.Fatal("GlobalSettings.ReduceAnimations = false, want true")
	}
	if !reduceAnimationsSignal.Peek() {
		t.Fatal("reduceAnimationsSignal should be true after enabling")
	}
	if got := svc.saved.Load(); got <= beforeSave {
		t.Fatalf("SaveSettings calls = %d, want more than %d", got, beforeSave)
	}
	if info, ok := tt.AccessByRole(ui.RoleSwitch, locales.SettingsLabelReduceAnimations()); !ok || !info.Checked {
		t.Fatalf("reduce-animations switch after click = %+v, ok=%v; want checked", info, ok)
	}

	// 切回其它主题后选项隐藏，但设置值保留；再切回手账仍为开启。
	if err := tt.Click(locales.SettingsThemeJournal()); err != nil {
		t.Fatalf("open theme select: %v", err)
	}
	if err := tt.Click(locales.SettingsThemeDefault()); err != nil {
		t.Fatalf("choose default theme: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText(locales.SettingsLabelReduceAnimations()) {
		t.Fatal("default theme should hide the reduce-animations option again")
	}
	if !GlobalSettings.ReduceAnimations {
		t.Fatal("hiding the option must not clear ReduceAnimations")
	}
	if err := tt.Click(locales.SettingsThemeDefault()); err != nil {
		t.Fatalf("open theme select again: %v", err)
	}
	if err := tt.Click(locales.SettingsThemeJournal()); err != nil {
		t.Fatalf("choose journal theme again: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if info, ok := tt.AccessByRole(ui.RoleSwitch, locales.SettingsLabelReduceAnimations()); !ok || !info.Checked {
		t.Fatalf("journal switch after switching back = %+v, ok=%v; want checked", info, ok)
	}
}

// TestJournalReduceAnimationsPersistsAcrossTransports 验证该设置经存储、RPC
// 往返后仍保留。
func TestJournalReduceAnimationsPersistsAcrossTransports(t *testing.T) {
	for _, tr := range testTransports {
		t.Run(tr, func(t *testing.T) {
			env := startUIE2E(t, tr, store.Settings{
				DefaultSaveDir:   t.TempDir(),
				Language:         "en",
				Theme:            string(api.ThemeJournal),
				ReduceAnimations: true,
			})
			if !env.client.Settings().ReduceAnimations {
				t.Fatalf("%s 握手设置丢失 ReduceAnimations", tr)
			}
			if !reduceAnimationsSignal.Peek() {
				t.Fatalf("%s syncTheme 未同步 reduceAnimationsSignal", tr)
			}
			snap := env.client.Settings()
			snap.ReduceAnimations = false
			if err := env.client.SaveSettings(snap); err != nil {
				t.Fatalf("SaveSettings: %v", err)
			}
			got := env.client.Settings()
			if got.ReduceAnimations {
				t.Fatalf("%s SaveSettings 后 ReduceAnimations 仍为 true", tr)
			}
		})
	}
}

// TestJournalButtonHoverIsSoft 锁定手账主题按钮悬停不再铺不透明的纯色
// SurfaceHover 色块，而是叠在半透明强调色晕染上、仍透出页面底色。
func TestJournalButtonHoverIsSoft(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	themeTestSetTheme(t, api.ThemeJournal, api.ColorSchemeLight)

	tt := ui.NewTester(func() {
		windowThemeEffect()
		ui.Column().
			Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(s.Palette.Background))).
			Children(func() {
				ui.Toolbar(func() {
					glassButton("HoverMe")
				})
			})
	}, 400, 120)
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleButton, "HoverMe")
	if !ok {
		t.Fatalf("hover test button not found in accessibility tree; texts = %q", tt.Texts())
	}
	sample := func() (uint8, uint8, uint8) {
		img := tt.Image()
		x := int(info.Bounds.X + 5)
		y := int(info.Bounds.Y + info.Bounds.H/2)
		c := img.RGBAAt(x, y)
		return c.R, c.G, c.B
	}
	r0, g0, b0 := sample()
	if r0 != 0xf3 || g0 != 0xea || b0 != 0xd7 {
		t.Fatalf("journal toolbar button should be transparent before hover, got (%d,%d,%d)", r0, g0, b0)
	}

	tt.MoveTo(info.Bounds.Center())
	tt.Frame()
	r, g, b := sample()
	// 强调色 #c96545 以 14% 叠在纸色 #f3ead7 上。
	wantR, wantG, wantB := float32(0xf3)*0.86+float32(0xc9)*0.14, float32(0xea)*0.86+float32(0x65)*0.14, float32(0xd7)*0.86+float32(0x45)*0.14
	if absDiff(int(r), int(wantR+0.5)) > 5 || absDiff(int(g), int(wantG+0.5)) > 5 || absDiff(int(b), int(wantB+0.5)) > 5 {
		t.Fatalf("journal hover = (%d,%d,%d), want translucent accent wash (~%d,%d,%d)", r, g, b, int(wantR+0.5), int(wantG+0.5), int(wantB+0.5))
	}
	if r == 0xf2 && g == 0xe8 && b == 0xd4 {
		t.Fatal("journal hover still shows the opaque SurfaceHover block")
	}
}

// TestJournalIconButtonIsFlat 锁定手账主题下工具栏之外的图标按钮（如设置页
// 返回按钮）也去掉默认按钮的白底描边，只保留悬停时的柔和晕染。
func TestJournalIconButtonIsFlat(t *testing.T) {
	settingsTestLocale(t, "en")
	themeTestReset(t)
	themeTestSetTheme(t, api.ThemeJournal, api.ColorSchemeLight)

	tt := ui.NewTester(func() {
		windowThemeEffect()
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Background(s.Palette.Background))).Children(func() {
			iconButton(iconBack, "Back", "Back", func() {})
		})
	}, 220, 100)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleButton, "Back")
	if !ok {
		t.Fatalf("back icon button not found in accessibility tree; texts = %q", tt.Texts())
	}
	sample := func() (uint8, uint8, uint8) {
		img := tt.Image()
		x := int(info.Bounds.X + 5)
		y := int(info.Bounds.Y + info.Bounds.H/2)
		c := img.RGBAAt(x, y)
		return c.R, c.G, c.B
	}
	if r, g, b := sample(); r != 0xf3 || g != 0xea || b != 0xd7 {
		t.Fatalf("journal icon button face = (%d,%d,%d), want transparent paper (#f3ead7)", r, g, b)
	}
	tt.MoveTo(info.Bounds.Center())
	tt.Frame()
	r, g, b := sample()
	wantR := float32(0xf3)*0.86 + float32(0xc9)*0.14
	wantG := float32(0xea)*0.86 + float32(0x65)*0.14
	wantB := float32(0xd7)*0.86 + float32(0x45)*0.14
	if absDiff(int(r), int(wantR+0.5)) > 5 || absDiff(int(g), int(wantG+0.5)) > 5 || absDiff(int(b), int(wantB+0.5)) > 5 {
		t.Fatalf("journal icon button hover = (%d,%d,%d), want translucent accent wash (~%d,%d,%d)", r, g, b, int(wantR+0.5), int(wantG+0.5), int(wantB+0.5))
	}
}

func absDiff(a, b int) int {
	if a < b {
		return b - a
	}
	return a - b
}
