// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"letgo/internal/api"
	"letgo/locales"
)

func TestAddTaskDialogProtocolFieldsVisibility(t *testing.T) {
	saveDir := t.TempDir()
	withAddTaskTestSettings(t, api.Settings{
		DefaultSaveDir: saveDir,
		DefaultThreads: 2,
		MinChunkSize:   1 << 20,
	})

	f := newAddTaskTestForm(t, &addTaskTestSvc{}, addTaskPreset{})
	tt := ui.NewTester(f.view, 900, 2400)
	defer tt.Close()

	has := func(label string) bool {
		_, ok := tt.Find(label)
		return ok
	}
	baseLabels := []string{
		locales.AddTaskUrlLabel(), locales.AddTaskPickTorrent(),
		locales.AddTaskSizeLabel(), locales.AddTaskPriorityLabel(),
		locales.AddTaskStartNowLabel(), locales.AddTaskSavePathLabel(),
	}
	advancedLabels := []string{
		locales.AddTaskScheduleStartLabel(), locales.AddTaskScheduleStopLabel(),
		locales.AddTaskGroupLabel(), locales.AddTaskDownloadLimitLabel(),
		locales.AddTaskUploadLimitLabel(), locales.AddTaskMirrorsLabel(),
	}
	protoLabels := []string{
		locales.EditTaskUserAgentLabel(), locales.EditTaskCookiesLabel(),
		locales.TaskAuthUsernameLabel(), locales.TaskAuthPasswordLabel(),
		locales.TaskAuthRefererLabel(), locales.TaskAuthHeadersLabel(),
		locales.TaskAuthInsecureTLSLabel(),
	}
	btLabels := []string{locales.AddTaskBtSequentialLabel(), locales.AddTaskBtFilesLabel()}

	// 刚打开（URL 为空）：只显示基础字段与「高级选项」折叠入口，其余字段一律隐藏。
	if f.advancedOpen.Peek() {
		t.Error("高级选项初始应折叠")
	}
	for _, l := range baseLabels {
		if !has(l) {
			t.Errorf("初始应显示基础字段 %q", l)
		}
	}
	if !has(locales.AddTaskAdvancedLabel()) {
		t.Error("初始应显示高级选项折叠入口")
	}
	for _, l := range append(append(append([]string(nil), advancedLabels...), protoLabels...), btLabels...) {
		if has(l) {
			t.Errorf("初始不应显示折叠区字段 %q", l)
		}
	}

	// 输入 HTTPS 但未展开高级选项时，协议字段仍保持折叠隐藏。
	f.url.Set("https://example.com/a.zip")
	tt.Frame()
	if !f.features.Peek().InsecureTLS || !f.features.Peek().HTTPHeaders {
		t.Fatalf("HTTPS 未识别出 TLS/HTTP 特性: %+v", f.features.Peek())
	}
	for _, l := range protoLabels {
		if has(l) {
			t.Errorf("高级选项折叠时 HTTPS 不应显示协议字段 %q", l)
		}
	}

	// 展开高级选项：显示高级通用字段；HTTPS 显示认证、HTTP 头与忽略证书，不显示 BT 选项。
	if err := tt.Click(locales.AddTaskAdvancedLabel()); err != nil {
		t.Fatalf("展开高级选项: %v", err)
	}
	tt.Frame()
	for _, l := range append(append([]string(nil), advancedLabels...), protoLabels...) {
		if !has(l) {
			t.Errorf("HTTPS 展开高级选项后应显示 %q", l)
		}
	}
	for _, l := range btLabels {
		if has(l) {
			t.Errorf("HTTPS 不应显示 BT 字段 %q", l)
		}
	}

	// FTP：即使高级选项折叠，用户名/密码也在基础区直接显示，其余协议项隐藏。
	if err := tt.Click(locales.AddTaskAdvancedLabel()); err != nil {
		t.Fatalf("收起高级选项: %v", err)
	}
	f.url.Set("ftp://example.com/pub/a.zip")
	tt.Frame()
	for _, l := range []string{locales.TaskAuthUsernameLabel(), locales.TaskAuthPasswordLabel()} {
		if !has(l) {
			t.Errorf("FTP 折叠高级选项时也应显示 %q", l)
		}
	}
	for _, l := range append(append([]string(nil), advancedLabels...), locales.EditTaskUserAgentLabel(), locales.EditTaskCookiesLabel(), locales.TaskAuthRefererLabel(), locales.TaskAuthHeadersLabel(), locales.TaskAuthInsecureTLSLabel()) {
		if has(l) {
			t.Errorf("FTP 折叠高级选项时不应显示 %q", l)
		}
	}

	// WebDAV：账号密码同样直接显示在折叠区外。
	f.url.Set("webdav://nas.local/share/a.zip")
	tt.Frame()
	if !has(locales.TaskAuthUsernameLabel()) || !has(locales.TaskAuthPasswordLabel()) {
		t.Error("WebDAV 折叠高级选项时应直接显示用户名密码")
	}
	if has(locales.TaskAuthInsecureTLSLabel()) {
		t.Error("WebDAV 忽略证书选项应收在高级选项内")
	}

	// 展开高级选项后切到 BT：显示 BT 选项，隐藏认证与 HTTP 头字段。
	if err := tt.Click(locales.AddTaskAdvancedLabel()); err != nil {
		t.Fatalf("重新展开高级选项: %v", err)
	}
	f.url.Set(testMagnetURL)
	tt.Frame()
	for _, l := range btLabels {
		if !has(l) {
			t.Errorf("BT 应显示 %q", l)
		}
	}
	for _, l := range protoLabels {
		if has(l) {
			t.Errorf("BT 不应显示 %q", l)
		}
	}

	// 再次折叠：即使 URL 已识别为 BT，折叠区内容也全部收起。
	if err := tt.Click(locales.AddTaskAdvancedLabel()); err != nil {
		t.Fatalf("收起高级选项: %v", err)
	}
	tt.Frame()
	for _, l := range append(append(append([]string(nil), advancedLabels...), protoLabels...), btLabels...) {
		if has(l) {
			t.Errorf("收起高级选项后不应显示 %q", l)
		}
	}

	// 重新展开并清空 URL：重新隐藏全部协议字段，镜像地址仍在。
	if err := tt.Click(locales.AddTaskAdvancedLabel()); err != nil {
		t.Fatalf("再次展开高级选项: %v", err)
	}
	f.url.Set("")
	tt.Frame()
	for _, l := range append(append([]string(nil), protoLabels...), btLabels...) {
		if has(l) {
			t.Errorf("清空 URL 后不应显示协议字段 %q", l)
		}
	}
	if !has(locales.AddTaskMirrorsLabel()) {
		t.Error("展开高级选项并清空 URL 后仍应显示镜像地址")
	}
}

func TestUniqueSavePath(t *testing.T) {
	dir := t.TempDir()

	// 文件不存在——返回原路径。
	got := uniqueSavePath(filepath.Join(dir, "download.bin"))
	if got != filepath.Join(dir, "download.bin") {
		t.Fatalf("non-existent should return as-is: %q", got)
	}

	// 创建一个同名文件，再调用应当返回 download(1).bin。
	if err := os.WriteFile(filepath.Join(dir, "download.bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got = uniqueSavePath(filepath.Join(dir, "download.bin"))
	want := filepath.Join(dir, "download(1).bin")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	// 如果 download.bin 与 download(1).bin 都已存在，应返回 download(2).bin。
	if err := os.WriteFile(filepath.Join(dir, "download(1).bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got = uniqueSavePath(filepath.Join(dir, "download.bin"))
	want = filepath.Join(dir, "download(2).bin")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	// 如果传入的路径已经是 (1) 形式，应跳过 (1)，从 (2) 开始。
	got = uniqueSavePath(filepath.Join(dir, "download(1).bin"))
	want = filepath.Join(dir, "download(2).bin")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	// 没有扩展名的文件也支持。
	if err := os.WriteFile(filepath.Join(dir, "noext"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got = uniqueSavePath(filepath.Join(dir, "noext"))
	want = filepath.Join(dir, "noext(1)")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestUniqueSavePathTreatsPartialAsOccupied(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "download.bin")
	if err := os.WriteFile(base+".part", []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := uniqueSavePath(base), filepath.Join(dir, "download(1).bin"); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestUniqueSavePathCompoundExt(t *testing.T) {
	dir := t.TempDir()

	// archive.tar.gz 已存在 → archive(1).tar.gz（不要把 (1) 插在 .tar 后面）。
	if err := os.WriteFile(filepath.Join(dir, "archive.tar.gz"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got := uniqueSavePath(filepath.Join(dir, "archive.tar.gz"))
	want := filepath.Join(dir, "archive(1).tar.gz")
	if got != want {
		t.Fatalf("tar.gz: got %q want %q", got, want)
	}

	// data.tar.bz2 已存在 → data(1).tar.bz2。
	if err := os.WriteFile(filepath.Join(dir, "data.tar.bz2"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got = uniqueSavePath(filepath.Join(dir, "data.tar.bz2"))
	want = filepath.Join(dir, "data(1).tar.bz2")
	if got != want {
		t.Fatalf("tar.bz2: got %q want %q", got, want)
	}

	// 同时存在 archive.tar.gz 与 archive(1).tar.gz，应继续递增到 (2)。
	if err := os.WriteFile(filepath.Join(dir, "archive(1).tar.gz"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got = uniqueSavePath(filepath.Join(dir, "archive.tar.gz"))
	want = filepath.Join(dir, "archive(2).tar.gz")
	if got != want {
		t.Fatalf("tar.gz chained: got %q want %q", got, want)
	}
}

func TestSplitExt(t *testing.T) {
	cases := []struct {
		base     string
		wantStem string
		wantExt  string
	}{
		{"archive.tar.gz", "archive", ".tar.gz"},
		{"archive.tar.xz", "archive", ".tar.xz"},
		{"file.bin", "file", ".bin"},
		{"noext", "noext", ""},
		{"multi.dotted.name.txt", "multi.dotted.name", ".txt"},
		{"UPPER.TAR.GZ", "UPPER", ".TAR.GZ"}, // splitExt 大小写不敏感匹配，但保留原大小写
	}
	for _, c := range cases {
		stem, ext := splitExt(c.base)
		if stem != c.wantStem || ext != c.wantExt {
			t.Errorf("splitExt(%q) = (%q, %q), want (%q, %q)",
				c.base, stem, ext, c.wantStem, c.wantExt)
		}
	}
}

// TestSplitExtForwardCompat 验证新增的压缩格式只需往 archiveCompressionExts 追加
// 一行就能立即支持新的复合扩展名——例如 .whl.gz、.crate.zst、.pkg.br。
func TestSplitExtForwardCompat(t *testing.T) {
	cases := []struct {
		base     string
		wantStem string
		wantExt  string
	}{
		// 任何"<anything>.<knownCompression>"形式都能被识别为复合扩展名。
		{"python-3.12.tar.gz", "python-3.12", ".tar.gz"},
		{"snapshot.img.zst", "snapshot", ".img.zst"},
		{"libfoo.crate.br", "libfoo", ".crate.br"},
		{"backup.cpio.xz", "backup", ".cpio.xz"},
		// 已知压缩格式单独出现时不应误判。
		{"archive.gz", "archive", ".gz"},
		// 非压缩扩展名（如 .txt）应保持普通单段扩展名行为。
		{"notes.tar.txt", "notes.tar", ".txt"},
	}
	for _, c := range cases {
		stem, ext := splitExt(c.base)
		if stem != c.wantStem || ext != c.wantExt {
			t.Errorf("splitExt(%q) = (%q, %q), want (%q, %q)",
				c.base, stem, ext, c.wantStem, c.wantExt)
		}
	}
}
