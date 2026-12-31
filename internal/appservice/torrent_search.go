// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package appservice

import (
	"context"
	"errors"

	"letgo/internal/api"
)

// torrentSearcher 抽象种子搜索客户端，便于测试替换上游索引。
type torrentSearcher interface {
	Search(ctx context.Context, query string, category int) ([]api.TorrentSearchItem, error)
}

// SetTorrentSearcher 注入自定义种子搜索客户端（测试或自建索引）。
func (s *Service) SetTorrentSearcher(ts torrentSearcher) {
	s.torrentSearcher = ts
}

func (s *Service) searchTorrents(ctx context.Context, p api.SearchTorrentsParams) ([]api.TorrentSearchItem, error) {
	if !s.Settings().TorrentSearch {
		return nil, errors.New("种子搜索未开启，请在设置 → 实验室中开启")
	}
	searcher := s.torrentSearcher
	if searcher == nil {
		return nil, errors.New("种子搜索引擎未配置，请在设置 → 实验室中开启种子搜索")
	}
	items, err := searcher.Search(ctx, p.Query, p.Category)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []api.TorrentSearchItem{}
	}
	return items, nil
}

// searchPluginManager 抽象搜索插件管理能力，便于测试替换搜索子进程。
type searchPluginManager interface {
	ListPlugins(ctx context.Context) ([]api.SearchPlugin, error)
	ReloadPlugins(ctx context.Context) ([]api.SearchPlugin, error)
	SetPluginEnabled(ctx context.Context, file string, enabled bool) ([]api.SearchPlugin, error)
	DeletePlugin(ctx context.Context, file string) ([]api.SearchPlugin, error)
	ImportPluginZip(ctx context.Context, data []byte) (api.SearchPluginImportZipResult, error)
}

// SetSearchPluginManager 注入自定义插件管理客户端（测试或自建搜索服务）。
func (s *Service) SetSearchPluginManager(pm searchPluginManager) {
	s.searchPlugins = pm
}

func (s *Service) searchPluginManagerOrErr() (searchPluginManager, error) {
	if !s.Settings().TorrentSearch {
		return nil, errors.New("种子搜索未开启，请在设置 → 实验室中开启")
	}
	if s.searchPlugins == nil {
		return nil, errors.New("种子搜索引擎未配置，请在设置 → 实验室中开启种子搜索")
	}
	return s.searchPlugins, nil
}

func normalizeSearchPlugins(in []api.SearchPlugin) []api.SearchPlugin {
	if in == nil {
		return []api.SearchPlugin{}
	}
	out := make([]api.SearchPlugin, len(in))
	for i, p := range in {
		if p.Categories == nil {
			p.Categories = []int{}
		}
		out[i] = p
	}
	return out
}

func (s *Service) listSearchPlugins(ctx context.Context) ([]api.SearchPlugin, error) {
	pm, err := s.searchPluginManagerOrErr()
	if err != nil {
		return nil, err
	}
	plugins, err := pm.ListPlugins(ctx)
	if err != nil {
		return nil, err
	}
	return normalizeSearchPlugins(plugins), nil
}

func (s *Service) reloadSearchPlugins(ctx context.Context) ([]api.SearchPlugin, error) {
	pm, err := s.searchPluginManagerOrErr()
	if err != nil {
		return nil, err
	}
	plugins, err := pm.ReloadPlugins(ctx)
	if err != nil {
		return nil, err
	}
	return normalizeSearchPlugins(plugins), nil
}

func (s *Service) setSearchPluginEnabled(ctx context.Context, p api.SearchPluginSetEnabledParams) ([]api.SearchPlugin, error) {
	pm, err := s.searchPluginManagerOrErr()
	if err != nil {
		return nil, err
	}
	plugins, err := pm.SetPluginEnabled(ctx, p.File, p.Enabled)
	if err != nil {
		return nil, err
	}
	return normalizeSearchPlugins(plugins), nil
}

func (s *Service) deleteSearchPlugin(ctx context.Context, file string) ([]api.SearchPlugin, error) {
	pm, err := s.searchPluginManagerOrErr()
	if err != nil {
		return nil, err
	}
	plugins, err := pm.DeletePlugin(ctx, file)
	if err != nil {
		return nil, err
	}
	return normalizeSearchPlugins(plugins), nil
}

func (s *Service) importSearchPluginZip(ctx context.Context, data []byte) ([]string, []api.SearchPlugin, error) {
	pm, err := s.searchPluginManagerOrErr()
	if err != nil {
		return nil, nil, err
	}
	res, err := pm.ImportPluginZip(ctx, data)
	if err != nil {
		return nil, nil, err
	}
	imported := res.Imported
	if imported == nil {
		imported = []string{}
	}
	return imported, normalizeSearchPlugins(res.Plugins), nil
}
