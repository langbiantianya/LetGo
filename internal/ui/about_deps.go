// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package ui

import "letgo/locales"

// aboutGoModURL 指向仓库里的 go.mod，供查看包含间接依赖在内的完整模块清单。
const aboutGoModURL = "https://github.com/langbiantianya/letgo/blob/master/go.mod"

// aboutDependency 是「关于」页列出的一项第三方依赖或内嵌资源。
// Module 是 go.mod 中的模块路径（内嵌资源为空），用于测试校验清单
// 覆盖全部直接依赖；License 为该组件自身的开源协议（SPDX 标识）。
type aboutDependency struct {
	Name    string
	URL     string
	License string
	Module  string
}

type aboutDependencyGroup struct {
	Label string
	Deps  []aboutDependency
}

// aboutDependencyGroups 返回「关于」页展示的第三方依赖与内嵌资源，
// 按用途分组；新增直接依赖或第三方资源时同步在这里补充。
func aboutDependencyGroups() []aboutDependencyGroup {
	return []aboutDependencyGroup{
		{
			Label: locales.SettingsAboutDepsGroupUI(),
			Deps: []aboutDependency{
				{Name: "MyGo", URL: "https://github.com/egoist/mygo", License: "MIT", Module: "github.com/egoist/mygo"},
				{Name: "Bubble Tea", URL: "https://github.com/charmbracelet/bubbletea", License: "MIT", Module: "github.com/charmbracelet/bubbletea"},
				{Name: "Bubbles", URL: "https://github.com/charmbracelet/bubbles", License: "MIT", Module: "github.com/charmbracelet/bubbles"},
				{Name: "Lip Gloss", URL: "https://github.com/charmbracelet/lipgloss", License: "MIT", Module: "github.com/charmbracelet/lipgloss"},
				{Name: "charmbracelet/x/ansi", URL: "https://github.com/charmbracelet/x/tree/main/ansi", License: "MIT", Module: "github.com/charmbracelet/x/ansi"},
			},
		},
		{
			Label: locales.SettingsAboutDepsGroupNet(),
			Deps: []aboutDependency{
				{Name: "anacrolix/torrent", URL: "https://github.com/anacrolix/torrent", License: "MPL-2.0", Module: "github.com/anacrolix/torrent"},
				{Name: "anacrolix/dht", URL: "https://github.com/anacrolix/dht", License: "MPL-2.0", Module: "github.com/anacrolix/dht/v2"},
				{Name: "jlaffaye/ftp", URL: "https://github.com/jlaffaye/ftp", License: "ISC", Module: "github.com/jlaffaye/ftp"},
				{Name: "Goja", URL: "https://github.com/dop251/goja", License: "MIT", Module: "github.com/dop251/goja"},
				{Name: "gopher-lua", URL: "https://github.com/yuin/gopher-lua", License: "MIT", Module: "github.com/yuin/gopher-lua"},
				{Name: "golang.org/x/crypto", URL: "https://cs.opensource.google/go/x/crypto", License: "BSD-3-Clause", Module: "golang.org/x/crypto"},
				{Name: "golang.org/x/net", URL: "https://cs.opensource.google/go/x/net", License: "BSD-3-Clause", Module: "golang.org/x/net"},
				{Name: "golang.org/x/sys", URL: "https://cs.opensource.google/go/x/sys", License: "BSD-3-Clause", Module: "golang.org/x/sys"},
				{Name: "golang.org/x/time", URL: "https://cs.opensource.google/go/x/time", License: "BSD-3-Clause", Module: "golang.org/x/time"},
			},
		},
		{
			Label: locales.SettingsAboutDepsGroupCore(),
			Deps: []aboutDependency{
				{Name: "modernc.org/sqlite", URL: "https://gitlab.com/cznic/sqlite", License: "BSD-3-Clause", Module: "modernc.org/sqlite"},
				{Name: "gRPC", URL: "https://github.com/grpc/grpc-go", License: "Apache-2.0", Module: "google.golang.org/grpc"},
				{Name: "Protobuf", URL: "https://github.com/protocolbuffers/protobuf-go", License: "BSD-3-Clause", Module: "google.golang.org/protobuf"},
				{Name: "YAML v3", URL: "https://github.com/yaml/go-yaml", License: "Apache-2.0 / MIT", Module: "go.yaml.in/yaml/v3"},
			},
		},
		{
			Label: locales.SettingsAboutDepsGroupAssets(),
			Deps: []aboutDependency{
				{Name: "LXGW Marker Gothic · 霞鹜漫黑", URL: "https://github.com/lxgw/LxgwMarkerGothic", License: "OFL-1.1"},
				{Name: "Lucide Icons", URL: "https://github.com/lucide-icons/lucide", License: "ISC"},
			},
		},
	}
}
