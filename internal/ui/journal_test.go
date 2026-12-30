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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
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
