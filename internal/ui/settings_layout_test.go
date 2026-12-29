// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/locales"
)

// renderSettingsTab 构造设置内容并切到指定页签,返回测试器。
func renderSettingsTab(t *testing.T, s api.Settings, tab func() string) *ui.Tester {
	t.Helper()
	settingsTestLocale(t, "zh-Hans")
	settingsTestSettings(t, s)
	tt := ui.NewTester(func() { buildSettingsContent(nil, nil, nil, nil) }, 1000, 1200)
	tt.Frame()
	if err := tt.Click(tab()); err != nil {
		t.Fatalf("click tab %q: %v", tab(), err)
	}
	tt.Frame()
	return tt
}

// TestSettingsTabs_ClassifyLimitsAndAdaptive 锁定设置页的新分类：
//   - 「下载」页合并承载自适应配置与通用下载项（独立「自适应」页签移除）；
//   - 「限速」页集中所有 HTTP/BT 限速与带宽预算参数；
//   - 「BitTorrent」页只保留 BT 专属配置。
func TestSettingsTabs_ClassifyLimitsAndAdaptive(t *testing.T) {
	s := api.Settings{
		DefaultSaveDir:      "/tmp",
		AdaptiveEnabled:     true,
		AdaptiveConcurrency: true,
		AdaptiveRetry:       true,
		BandwidthBroker:     true,
	}

	download := renderSettingsTab(t, s, locales.SettingsTabDownload)
	if download.HasExactText(locales.SettingsTabAdaptive()) {
		t.Errorf("standalone adaptive tab %q still exists", locales.SettingsTabAdaptive())
	}
	for _, label := range []func() string{
		locales.SettingsLabelSaveDir,
		locales.SettingsLabelMaxConcurrent,
		locales.SettingsLabelMinChunk,
		locales.SettingsLabelAdaptiveEnabled,
		locales.SettingsLabelAdaptiveConcurrency,
		locales.SettingsLabelAdaptiveMinConcurrency,
		locales.SettingsLabelAdaptiveMaxConcurrency,
		locales.SettingsLabelAdaptiveRetry,
		locales.SettingsLabelMultiSource,
		locales.SettingsLabelResetSourceProfiles,
	} {
		if !download.HasText(label()) {
			t.Errorf("merged download pane is missing %q", label())
		}
	}
	// 自适应并发与智能重试开启时，固定线程数与固定重试次数失效隐藏。
	for _, label := range []func() string{
		locales.SettingsLabelThreads,
		locales.SettingsLabelMaxRetries,
		locales.SettingsLabelDownloadLimit,
	} {
		if download.HasText(label()) {
			t.Errorf("download pane should hide %q while adaptive sub-options are on", label())
		}
	}

	limit := renderSettingsTab(t, s, locales.SettingsTabLimit)
	for _, label := range []func() string{
		locales.SettingsLabelDownloadLimit,
		locales.SettingsLabelUploadLimit,
		locales.SettingsLabelBandwidthBroker,
		locales.SettingsLabelBandwidthBTDownloadWeight,
		locales.SettingsLabelBandwidthSchedule,
	} {
		if !limit.HasText(label()) {
			t.Errorf("limit pane is missing %q", label())
		}
	}
	// 限速已拆成「全局下行限速」与「全局上行限速」，旧的独立 BT
	// 限速入口不再出现。
	for _, label := range []func() string{
		locales.SettingsLabelBtDownloadLimit,
		locales.SettingsLabelBtUploadLimit,
	} {
		if limit.HasText(label()) {
			t.Errorf("limit pane still shows legacy BT limit option %q", label())
		}
	}

	bt := renderSettingsTab(t, s, locales.SettingsTabBittorrent)
	for _, label := range []func() string{
		locales.SettingsLabelBtPort,
		locales.SettingsLabelBtMaxConcurrent,
		locales.SettingsLabelBtMaxSeeding,
		locales.SettingsLabelBtMaxDownloadConns,
		locales.SettingsLabelBtMaxUploadConns,
	} {
		if !bt.HasExactText(label()) {
			t.Errorf("BT pane is missing %q", label())
		}
	}
	for _, label := range []func() string{
		locales.SettingsLabelBtDownloadLimit,
		locales.SettingsLabelBtUploadLimit,
	} {
		if bt.HasExactText(label()) {
			t.Errorf("BT pane still shows merged/moved setting %q", label())
		}
	}
	// BT 并发上限去掉「BT」前缀后与全局并发上限文案相同；每个字段的
	// 文案在渲染树中出现次数相同，用出现次数确认 BT 页只有 BT 字段、
	// 没有混入全局字段。
	want := exactTextCount(bt, locales.SettingsLabelBtMaxDownloadConns())
	if got := exactTextCount(bt, locales.SettingsLabelMaxConcurrent()); got != want {
		t.Errorf("BT pane shows %q %d times, want %d (single field)", locales.SettingsLabelMaxConcurrent(), got, want)
	}
}

// TestSettingsTabs_HideIneffectiveAdaptiveOptions 锁定合并后下载页与限速页的显隐：
//   - 自适应总开关关闭时所有自适应子选项/带宽预算配置隐藏，手动线程数与重试次数显示；
//   - 自适应并发关闭时并发上下限隐藏，但手动线程数恢复显示；
//   - 智能重试关闭时手动最大重试次数显示，开启时隐藏；
//   - 带宽预算关闭时权重与时段限速表隐藏。
func TestSettingsTabs_HideIneffectiveAdaptiveOptions(t *testing.T) {
	t.Run("adaptive off", func(t *testing.T) {
		s := api.Settings{DefaultSaveDir: "/tmp"}
		download := renderSettingsTab(t, s, locales.SettingsTabDownload)
		if !download.HasText(locales.SettingsLabelAdaptiveEnabled()) {
			t.Error("adaptive total switch should stay visible when off")
		}
		for _, label := range []func() string{
			locales.SettingsLabelAdaptiveConcurrency,
			locales.SettingsLabelAdaptiveMinConcurrency,
			locales.SettingsLabelAdaptiveMaxConcurrency,
			locales.SettingsLabelAdaptiveRetry,
			locales.SettingsLabelMultiSource,
			locales.SettingsLabelResetSourceProfiles,
		} {
			if download.HasText(label()) {
				t.Errorf("download pane shows ineffective adaptive option %q while adaptive is off", label())
			}
		}
		for _, label := range []func() string{
			locales.SettingsLabelThreads,
			locales.SettingsLabelMaxRetries,
		} {
			if !download.HasText(label()) {
				t.Errorf("manual option %q should stay visible while adaptive is off", label())
			}
		}

		limit := renderSettingsTab(t, s, locales.SettingsTabLimit)
		for _, label := range []func() string{
			locales.SettingsLabelDownloadLimit,
			locales.SettingsLabelUploadLimit,
		} {
			if !limit.HasText(label()) {
				t.Errorf("fixed limit %q should stay visible while adaptive is off", label())
			}
		}
		for _, label := range []func() string{
			locales.SettingsLabelBandwidthBroker,
			locales.SettingsLabelBandwidthBTDownloadWeight,
			locales.SettingsLabelBandwidthBTUploadWeight,
			locales.SettingsLabelBandwidthSchedule,
		} {
			if limit.HasText(label()) {
				t.Errorf("limit pane shows ineffective option %q while adaptive is off", label())
			}
		}
	})

	t.Run("adaptive on concurrency off retry off broker off", func(t *testing.T) {
		s := api.Settings{
			DefaultSaveDir:      "/tmp",
			AdaptiveEnabled:     true,
			AdaptiveConcurrency: false,
			AdaptiveRetry:       false,
			BandwidthBroker:     false,
		}
		download := renderSettingsTab(t, s, locales.SettingsTabDownload)
		for _, label := range []func() string{
			locales.SettingsLabelAdaptiveConcurrency,
			locales.SettingsLabelAdaptiveRetry,
			locales.SettingsLabelMultiSource,
			locales.SettingsLabelResetSourceProfiles,
			locales.SettingsLabelThreads,
			locales.SettingsLabelMaxRetries,
		} {
			if !download.HasText(label()) {
				t.Errorf("merged download pane is missing %q", label())
			}
		}
		for _, label := range []func() string{
			locales.SettingsLabelAdaptiveMinConcurrency,
			locales.SettingsLabelAdaptiveMaxConcurrency,
		} {
			if download.HasText(label()) {
				t.Errorf("download pane shows %q while adaptive concurrency is off", label())
			}
		}

		limit := renderSettingsTab(t, s, locales.SettingsTabLimit)
		if !limit.HasText(locales.SettingsLabelBandwidthBroker()) {
			t.Error("limit pane should show bandwidth broker switch when adaptive is on")
		}
		for _, label := range []func() string{
			locales.SettingsLabelBandwidthBTDownloadWeight,
			locales.SettingsLabelBandwidthBTUploadWeight,
			locales.SettingsLabelBandwidthSchedule,
		} {
			if limit.HasText(label()) {
				t.Errorf("limit pane shows %q while bandwidth broker is off", label())
			}
		}
	})

	t.Run("toggle adaptive switch hides manual fields dynamically", func(t *testing.T) {
		s := api.Settings{
			DefaultSaveDir:      "/tmp",
			AdaptiveEnabled:     false,
			AdaptiveConcurrency: true,
			AdaptiveRetry:       true,
		}
		download := renderSettingsTab(t, s, locales.SettingsTabDownload)
		if !download.HasText(locales.SettingsLabelThreads()) || !download.HasText(locales.SettingsLabelMaxRetries()) {
			t.Fatal("manual threads/retries should be visible before enabling adaptive")
		}
		if err := download.Click(locales.SettingsLabelAdaptiveEnabled()); err != nil {
			t.Fatalf("click adaptive switch: %v", err)
		}
		download.Frame()
		download.Frame()
		if !GlobalSettings.AdaptiveEnabled {
			t.Fatal("clicking adaptive switch did not enable AdaptiveEnabled")
		}
		for _, label := range []func() string{
			locales.SettingsLabelThreads,
			locales.SettingsLabelMaxRetries,
		} {
			if download.HasText(label()) {
				t.Errorf("option %q should be hidden after enabling adaptive", label())
			}
		}
	})
}

// TestSettingsPageKeepsIndependentBTConcurrency 锁定全局与 BT 并发上限
// 彼此独立：打开设置页不应把 BT 上限对齐到全局值，也不产生额外保存。
func TestSettingsPageKeepsIndependentBTConcurrency(t *testing.T) {
	settingsTestLocale(t, "zh-Hans")
	settingsTestSettings(t, api.Settings{
		DefaultSaveDir:  "/tmp",
		MaxConcurrent:   4,
		BTMaxConcurrent: 2,
	})

	svc := &recordingSvc{}
	tt := ui.NewTester(func() { buildSettingsContent(svc, nil, nil, nil) }, 900, 700)
	tt.Frame()
	tt.Frame()
	if GlobalSettings.MaxConcurrent != 4 || GlobalSettings.BTMaxConcurrent != 2 {
		t.Fatalf("concurrency = %d/%d, want 4/2 untouched",
			GlobalSettings.MaxConcurrent, GlobalSettings.BTMaxConcurrent)
	}
	if got := svc.saved.Load(); got != 0 {
		t.Fatalf("SaveSettings calls = %d, want 0 on open", got)
	}
}

// TestConcurrencySignalsAreIndependent 锁定全局与 BT 的并发上限分别写入
// 各自字段，非法输入不采纳。
func TestConcurrencySignalsAreIndependent(t *testing.T) {
	settingsTestSettings(t, api.Settings{
		DefaultSaveDir:  "/tmp",
		MaxConcurrent:   3,
		BTMaxConcurrent: 2,
	})

	var persisted atomic.Int32
	var maxSig, btSig *ui.Signal[string]
	tt := ui.NewTester(func() {
		maxSig = newMaxConcurrentSignal(func() { persisted.Add(1) })
		btSig = newBTMaxConcurrentSignal(func() { persisted.Add(1) })
	}, 320, 120)
	tt.Frame()
	tt.Frame()
	if got := maxSig.Peek(); got != "3" {
		t.Fatalf("initial max concurrent text = %q, want 3", got)
	}
	if got := btSig.Peek(); got != "2" {
		t.Fatalf("initial BT max concurrent text = %q, want 2", got)
	}

	maxSig.Set("5")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.MaxConcurrent != 5 || GlobalSettings.BTMaxConcurrent != 2 {
		t.Fatalf("global concurrent = %d/%d, want 5/2",
			GlobalSettings.MaxConcurrent, GlobalSettings.BTMaxConcurrent)
	}
	if got := persisted.Load(); got != 1 {
		t.Fatalf("persist calls = %d, want 1", got)
	}

	btSig.Set("4")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.MaxConcurrent != 5 || GlobalSettings.BTMaxConcurrent != 4 {
		t.Fatalf("BT concurrent = %d/%d, want 5/4",
			GlobalSettings.MaxConcurrent, GlobalSettings.BTMaxConcurrent)
	}
	if got := persisted.Load(); got != 2 {
		t.Fatalf("persist calls = %d, want 2", got)
	}

	maxSig.Set("0")
	btSig.Set("0")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.MaxConcurrent != 5 || GlobalSettings.BTMaxConcurrent != 4 {
		t.Fatalf("invalid input changed concurrency to %d/%d",
			GlobalSettings.MaxConcurrent, GlobalSettings.BTMaxConcurrent)
	}
	if got := persisted.Load(); got != 2 {
		t.Fatalf("invalid input persisted, calls = %d, want 2", got)
	}
}

// TestSettingsPageAlignsLegacySpeedLimitOnOpen 锁定旧数据里分开保存的
// HTTP/FTP、BT 下载、BT 上传限速在打开设置页时迁移到全局下行/上行两个
// 权威字段 DownloadLimitKiB / UploadLimitKiB，并清空旧的 BT 独立限速字段。
func TestSettingsPageAlignsLegacySpeedLimitOnOpen(t *testing.T) {
	settingsTestLocale(t, "zh-Hans")
	settingsTestSettings(t, api.Settings{
		DefaultSaveDir:     "/tmp",
		MaxConcurrent:      3,
		BTMaxConcurrent:    3,
		DownloadLimitKiB:   200,
		BTDownloadLimitKiB: 100,
		BTUploadLimitKiB:   50,
	})

	svc := &recordingSvc{}
	tt := ui.NewTester(func() { buildSettingsContent(svc, nil, nil, nil) }, 900, 700)
	tt.Frame()
	tt.Frame()
	if GlobalSettings.DownloadLimitKiB != 200 || GlobalSettings.UploadLimitKiB != 50 ||
		GlobalSettings.BTDownloadLimitKiB != 0 || GlobalSettings.BTUploadLimitKiB != 0 {
		t.Fatalf("limits = down:%d up:%d bt:%d/%d, want 200/50 migrated and BT zeroed",
			GlobalSettings.DownloadLimitKiB, GlobalSettings.UploadLimitKiB,
			GlobalSettings.BTDownloadLimitKiB, GlobalSettings.BTUploadLimitKiB)
	}
	if got := svc.saved.Load(); got != 1 {
		t.Fatalf("SaveSettings calls = %d, want 1 after alignment", got)
	}
}

// TestEffectiveGlobalLimitKiB 锁定旧数据回退规则的优先级：
//   - 下行：DownloadLimitKiB 已设置时以它为准；否则取 BT 两项的最大值；
//   - 上行：UploadLimitKiB 已设置时以它为准；否则回退到 BTUploadLimitKiB。
func TestEffectiveGlobalLimitKiB(t *testing.T) {
	downCases := []struct {
		name string
		s    api.Settings
		want int
	}{
		{"prefer download", api.Settings{DownloadLimitKiB: 200, BTDownloadLimitKiB: 100, BTUploadLimitKiB: 50}, 200},
		{"fallback bt download", api.Settings{BTDownloadLimitKiB: 300, BTUploadLimitKiB: 50}, 300},
		{"fallback bt upload", api.Settings{BTUploadLimitKiB: 80}, 80},
		{"all unset", api.Settings{}, 0},
	}
	for _, tc := range downCases {
		t.Run("down/"+tc.name, func(t *testing.T) {
			if got := effectiveGlobalDownloadLimitKiB(tc.s); got != tc.want {
				t.Fatalf("effectiveGlobalDownloadLimitKiB = %d, want %d", got, tc.want)
			}
		})
	}
	upCases := []struct {
		name string
		s    api.Settings
		want int
	}{
		{"prefer upload", api.Settings{UploadLimitKiB: 120, BTUploadLimitKiB: 50}, 120},
		{"fallback bt upload", api.Settings{BTUploadLimitKiB: 50}, 50},
		{"all unset", api.Settings{}, 0},
	}
	for _, tc := range upCases {
		t.Run("up/"+tc.name, func(t *testing.T) {
			if got := effectiveGlobalUploadLimitKiB(tc.s); got != tc.want {
				t.Fatalf("effectiveGlobalUploadLimitKiB = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestGlobalSpeedLimitWritesCanonicalField 锁定「全局下行限速」与「全局
// 上行限速」两个输入分别只写权威字段 DownloadLimitKiB / UploadLimitKiB，
// 并清零旧的 BT 独立限速字段（保证设为 0 不限速时旧数据不会把它兜底
// 回来）；非法输入不采纳；两者互不干扰。
func TestGlobalSpeedLimitWritesCanonicalField(t *testing.T) {
	settingsTestSettings(t, api.Settings{
		DownloadLimitKiB:   128,
		UploadLimitKiB:     64,
		BTDownloadLimitKiB: 128,
		BTUploadLimitKiB:   64,
	})

	var persisted atomic.Int32
	var downSig, upSig *ui.Signal[string]
	tt := ui.NewTester(func() {
		downSig = newDownloadLimitSignal(func() { persisted.Add(1) })
		upSig = newUploadLimitSignal(func() { persisted.Add(1) })
	}, 320, 160)
	tt.Frame()
	tt.Frame()
	if got := downSig.Peek(); got != "128" {
		t.Fatalf("initial download limit text = %q, want 128", got)
	}
	if got := upSig.Peek(); got != "64" {
		t.Fatalf("initial upload limit text = %q, want 64", got)
	}

	downSig.Set("512")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.DownloadLimitKiB != 512 || GlobalSettings.UploadLimitKiB != 64 ||
		GlobalSettings.BTDownloadLimitKiB != 0 || GlobalSettings.BTUploadLimitKiB != 0 {
		t.Fatalf("after download edit = down:%d up:%d bt:%d/%d, want 512/64/0/0",
			GlobalSettings.DownloadLimitKiB, GlobalSettings.UploadLimitKiB,
			GlobalSettings.BTDownloadLimitKiB, GlobalSettings.BTUploadLimitKiB)
	}
	if got := persisted.Load(); got != 1 {
		t.Fatalf("persist calls = %d, want 1", got)
	}

	upSig.Set("32")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.DownloadLimitKiB != 512 || GlobalSettings.UploadLimitKiB != 32 {
		t.Fatalf("after upload edit = down:%d up:%d, want 512/32",
			GlobalSettings.DownloadLimitKiB, GlobalSettings.UploadLimitKiB)
	}
	if got := persisted.Load(); got != 2 {
		t.Fatalf("persist calls = %d, want 2", got)
	}

	// 设为 0 表示该方向不限速，另一方向不受影响。
	downSig.Set("0")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.DownloadLimitKiB != 0 || GlobalSettings.UploadLimitKiB != 32 {
		t.Fatalf("zero down = down:%d up:%d, want 0/32",
			GlobalSettings.DownloadLimitKiB, GlobalSettings.UploadLimitKiB)
	}
	if got := persisted.Load(); got != 3 {
		t.Fatalf("persist calls = %d, want 3", got)
	}

	upSig.Set("0")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.UploadLimitKiB != 0 {
		t.Fatalf("zero up = %d, want 0 (unlimited)", GlobalSettings.UploadLimitKiB)
	}
	if got := persisted.Load(); got != 4 {
		t.Fatalf("persist calls = %d, want 4", got)
	}

	downSig.Set("not-a-number")
	tt.Frame()
	tt.Frame()
	if GlobalSettings.DownloadLimitKiB != 0 {
		t.Fatalf("invalid input changed limit to %d", GlobalSettings.DownloadLimitKiB)
	}
	if got := persisted.Load(); got != 4 {
		t.Fatalf("invalid input persisted, calls = %d, want 4", got)
	}
}
