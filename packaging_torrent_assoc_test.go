// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package main

import (
	"os"
	"strings"
	"testing"
)

func readPackagingFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func requireFragments(t *testing.T, name, content string, fragments ...string) {
	t.Helper()
	for _, want := range fragments {
		if !strings.Contains(content, want) {
			t.Errorf("%s is missing %q", name, want)
		}
	}
}

// TestTorrentDoubleClickAssociationAcrossInstallers 锁定三端安装包对双击 .torrent
// 的关联声明，避免只改了 macOS 而 Linux / Windows 的安装入口悄悄退化：
//   - Linux 原生包与 Flatpak 的桌面入口声明 application/x-bittorrent，Exec 使用 %U
//     以接收一个或多个种子文件/URL；
//   - Windows MSI(WiX) 与 EXE(Inno Setup) 把 .torrent 关联到 LGDM.Torrent，打开命令
//     是 "<install>\lgdm.exe" "%1"，EXE 另开 ChangesAssociations 让资源管理器刷新；
//   - macOS Info.plist 声明 .torrent 文档类型。
func TestTorrentDoubleClickAssociationAcrossInstallers(t *testing.T) {
	t.Run("linux desktop entry", func(t *testing.T) {
		desktop := readPackagingFile(t, "conf/lgo_download_manager.desktop")
		requireFragments(t, "desktop entry", desktop,
			"MimeType=x-scheme-handler/lgom;application/x-bittorrent;",
		)
		var execLine string
		for _, line := range strings.Split(desktop, "\n") {
			if strings.HasPrefix(line, "Exec=") {
				execLine = line
			}
		}
		if !strings.HasSuffix(execLine, " %U") {
			t.Fatalf("desktop Exec line = %q, want a %%U field code so multiple .torrent files/URLs are passed", execLine)
		}
	})

	t.Run("linux native package scripts", func(t *testing.T) {
		script := readPackagingFile(t, "scripts/package_linux.sh")
		requireFragments(t, "package_linux.sh", script,
			"Exec=lgdm %U",
			"application/x-bittorrent",
			"update-desktop-database",
		)
	})

	t.Run("linux flatpak", func(t *testing.T) {
		manifest := readPackagingFile(t, "org.langbiantianya.LGDM.yml")
		requireFragments(t, "flatpak manifest", manifest,
			"path: conf/lgo_download_manager.desktop",
			"--filesystem=home",
		)
		metainfo := readPackagingFile(t, "flatpak/org.langbiantianya.LGDM.metainfo.xml")
		requireFragments(t, "flatpak metainfo", metainfo,
			"<mediatype>application/x-bittorrent</mediatype>",
		)
	})

	t.Run("windows msi", func(t *testing.T) {
		wxs := readPackagingFile(t, "installer/lgdm.wxs")
		requireFragments(t, "installer/lgdm.wxs", wxs,
			`Key="Software\Classes\.torrent"`,
			`Value="LGDM.Torrent"`,
			`Key="Software\Classes\.torrent\OpenWithProgids"`,
			`Key="Software\Classes\LGDM.Torrent\shell\open\command"`,
			`Value="&quot;[INSTALLFOLDER]lgdm.exe&quot; &quot;%1&quot;"`,
		)
	})

	t.Run("windows exe", func(t *testing.T) {
		iss := readPackagingFile(t, "installer/installer.iss")
		requireFragments(t, "installer/installer.iss", iss,
			`Subkey: "Software\Classes\.torrent"; ValueType: string; ValueName: ""; ValueData: "LGDM.Torrent"`,
			`Subkey: "Software\Classes\.torrent\OpenWithProgids"; ValueType: string; ValueName: "LGDM.Torrent"`,
			`Subkey: "Software\Classes\LGDM.Torrent\shell\open\command"`,
			`ValueData: """{app}\{#MyAppExeName}"" ""%1"""`,
			"ChangesAssociations=yes",
		)
	})

	t.Run("macos info plist", func(t *testing.T) {
		plist := readPackagingFile(t, "installer/macos/Info.plist")
		requireFragments(t, "Info.plist", plist,
			"<key>CFBundleDocumentTypes</key>",
			"<key>CFBundleTypeExtensions</key>",
			"<string>torrent</string>",
			"<string>application/x-bittorrent</string>",
			"<string>lgom</string>",
		)
	})
}
