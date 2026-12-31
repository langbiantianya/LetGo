// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultTrackers 是公开 tracker 列表，同时用于 BEP 15 scrape 排序与磁力链接。
var DefaultTrackers = []string{
	"udp://tracker.opentrackr.org:1337/announce",
	"udp://open.demonii.com:1337/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://exodus.desync.com:6969/announce",
	"udp://open.stealth.si:80/announce",
	"udp://tracker.dler.org:6969/announce",
	"udp://tracker.qu.ax:6969/announce",
	"udp://tracker-udp.gbitt.info:80/announce",
	"http://nyaa.tracker.wf:7777/announce",
	"http://t.nyaatracker.com/announce",
	"http://opentracker.acgnx.se/announce",
	"udp://104.143.10.61:8000/announce",
	"udp://t.overflow.biz:6969/announce",
	"udp://tracker.skynetcloud.site:6969/announce",
	"http://tracker1.itzmx.com:8080/announce",
	"http://tracker.renfei.net:8080/announce",
}

// Config 是搜索子进程的完整运行配置。
type Config struct {
	ConfigDir string
	DBPath    string

	CrawlerEnabled bool
	DHTPort        int
	Samplers       int
	MetaWorkers    int
	MetaTimeout    time.Duration
	MaxFiles       int
	ScrapeEnabled  bool
	Trackers       []string

	FeedsEnabled    bool
	Feeds           []string
	FeedKeywordURL  string
	FeedKeywords    []string
	FeedInterval    time.Duration
	FeedWorkers     int
	FeedMetaTimeout time.Duration

	// EngineSyncEnabled 开启后周期读取 <config>/engine.json，从运行中的
	// 下载引擎导出 BT 任务的已缓存 .torrent 元数据并写入本地索引。
	EngineSyncEnabled  bool
	EngineSyncInterval time.Duration

	PluginDir        string
	PluginTimeout    time.Duration
	PluginMaxResults int
	SearchTimeout    time.Duration
	MaxResults       int
	ProxyURL         string

	// FilterAdult / FilterSpam 开启后，内置 DHT/RSS 索引在入库前分别丢弃
	// 命中成人内容 / 垃圾内容特征（关键词、域名、JAV 番号、关键词堆砌、
	// 随机文件名等）的种子。只影响新入库记录，不影响插件搜索结果。
	FilterAdult bool
	FilterSpam  bool
}

// DefaultConfig 返回给定配置目录下的默认配置。爬虫采样数、元数据抓取
// worker 与 RSS 抓取 worker 每次启动时按当前机器的 CPU 与内存计算；
// RSS 馈源默认留空，由用户自行配置 feeds。
func DefaultConfig(configDir string) Config {
	hw := detectHardware()
	samplers, metaWorkers, feedWorkers := deriveResourceDefaults(hw.CPUs, hw.MemoryBytes)
	return Config{
		ConfigDir:          configDir,
		DBPath:             filepath.Join(configDir, "search.sqlite"),
		CrawlerEnabled:     true,
		DHTPort:            0,
		Samplers:           samplers,
		MetaWorkers:        metaWorkers,
		MetaTimeout:        45 * time.Second,
		MaxFiles:           50,
		ScrapeEnabled:      true,
		Trackers:           append([]string(nil), DefaultTrackers...),
		FeedsEnabled:       true,
		Feeds:              nil,
		FeedKeywordURL:     "",
		FeedKeywords:       nil,
		FeedInterval:       30 * time.Minute,
		FeedWorkers:        feedWorkers,
		FeedMetaTimeout:    90 * time.Second,
		EngineSyncEnabled:  true,
		EngineSyncInterval: 15 * time.Second,
		PluginDir:          filepath.Join(configDir, "search-plugins"),
		PluginTimeout:      10 * time.Second,
		PluginMaxResults:   200,
		SearchTimeout:      15 * time.Second,
		MaxResults:         200,
	}
}

// fileDuration 支持 JSON 中写 "45s" 或数字秒数。
type fileDuration time.Duration

func (d *fileDuration) UnmarshalJSON(b []byte) error {
	raw := strings.TrimSpace(string(b))
	if raw == "null" {
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if strings.TrimSpace(s) == "" {
			return nil
		}
		v, err := time.ParseDuration(s)
		if err != nil {
			if n, err2 := time.ParseDuration(s + "s"); err2 == nil {
				*d = fileDuration(n)
				return nil
			}
			return fmt.Errorf("invalid duration %q: %w", s, err)
		}
		*d = fileDuration(v)
		return nil
	}
	var secs float64
	if err := json.Unmarshal(b, &secs); err != nil {
		return err
	}
	*d = fileDuration(time.Duration(secs * float64(time.Second)))
	return nil
}

// fileConfig 是 <config>/search-config.json 的可选字段集合；nil 表示沿用默认值。
type fileConfig struct {
	CrawlerEnabled     *bool         `json:"crawler_enabled"`
	DHTPort            *int          `json:"dht_port"`
	Samplers           *int          `json:"samplers"`
	MetaWorkers        *int          `json:"meta_workers"`
	MetaTimeout        *fileDuration `json:"meta_timeout"`
	MaxFiles           *int          `json:"max_files"`
	ScrapeEnabled      *bool         `json:"scrape_enabled"`
	Trackers           *[]string     `json:"trackers"`
	FeedsEnabled       *bool         `json:"feeds_enabled"`
	Feeds              *[]string     `json:"feeds"`
	FeedKeywordURL     *string       `json:"feed_keyword_url"`
	FeedKeywords       *[]string     `json:"feed_keywords"`
	FeedInterval       *fileDuration `json:"feed_interval"`
	FeedWorkers        *int          `json:"feed_workers"`
	FeedMetaTimeout    *fileDuration `json:"feed_meta_timeout"`
	EngineSyncEnabled  *bool         `json:"engine_sync_enabled"`
	EngineSyncInterval *fileDuration `json:"engine_sync_interval"`
	PluginDir          *string       `json:"plugin_dir"`
	PluginTimeout      *fileDuration `json:"plugin_timeout"`
	PluginMaxResults   *int          `json:"plugin_max_results"`
	SearchTimeout      *fileDuration `json:"search_timeout"`
	MaxResults         *int          `json:"max_results"`
	ProxyURL           *string       `json:"proxy_url"`
	FilterAdult        *bool         `json:"filter_adult"`
	FilterSpam         *bool         `json:"filter_spam"`
}

// LoadConfig 读取 <config>/search-config.json（文件不存在时使用默认值）。
func LoadConfig(configDir, path string) (Config, error) {
	cfg := DefaultConfig(configDir)
	if path == "" {
		if configDir == "" {
			return cfg, nil
		}
		path = filepath.Join(configDir, "search-config.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, err
	}
	var fc fileConfig
	if err := json.Unmarshal(data, &fc); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if fc.CrawlerEnabled != nil {
		cfg.CrawlerEnabled = *fc.CrawlerEnabled
	}
	if fc.DHTPort != nil {
		cfg.DHTPort = *fc.DHTPort
	}
	if fc.Samplers != nil {
		cfg.Samplers = *fc.Samplers
	}
	if fc.MetaWorkers != nil {
		cfg.MetaWorkers = *fc.MetaWorkers
	}
	if fc.MetaTimeout != nil {
		cfg.MetaTimeout = time.Duration(*fc.MetaTimeout)
	}
	if fc.MaxFiles != nil {
		cfg.MaxFiles = *fc.MaxFiles
	}
	if fc.ScrapeEnabled != nil {
		cfg.ScrapeEnabled = *fc.ScrapeEnabled
	}
	if fc.Trackers != nil {
		cfg.Trackers = append([]string(nil), (*fc.Trackers)...)
	}
	if fc.FeedsEnabled != nil {
		cfg.FeedsEnabled = *fc.FeedsEnabled
	}
	if fc.Feeds != nil {
		cfg.Feeds = append([]string(nil), (*fc.Feeds)...)
	}
	if fc.FeedKeywordURL != nil {
		cfg.FeedKeywordURL = *fc.FeedKeywordURL
	}
	if fc.FeedKeywords != nil {
		cfg.FeedKeywords = append([]string(nil), (*fc.FeedKeywords)...)
	}
	if fc.FeedInterval != nil {
		cfg.FeedInterval = time.Duration(*fc.FeedInterval)
	}
	if fc.FeedWorkers != nil {
		cfg.FeedWorkers = *fc.FeedWorkers
	}
	if fc.FeedMetaTimeout != nil {
		cfg.FeedMetaTimeout = time.Duration(*fc.FeedMetaTimeout)
	}
	if fc.EngineSyncEnabled != nil {
		cfg.EngineSyncEnabled = *fc.EngineSyncEnabled
	}
	if fc.EngineSyncInterval != nil {
		cfg.EngineSyncInterval = time.Duration(*fc.EngineSyncInterval)
	}
	if fc.PluginDir != nil {
		dir := strings.TrimSpace(*fc.PluginDir)
		if dir != "" && !filepath.IsAbs(dir) && configDir != "" {
			dir = filepath.Join(configDir, dir)
		}
		cfg.PluginDir = dir
	}
	if fc.PluginTimeout != nil {
		cfg.PluginTimeout = time.Duration(*fc.PluginTimeout)
	}
	if fc.PluginMaxResults != nil {
		cfg.PluginMaxResults = *fc.PluginMaxResults
	}
	if fc.SearchTimeout != nil {
		cfg.SearchTimeout = time.Duration(*fc.SearchTimeout)
	}
	if fc.MaxResults != nil {
		cfg.MaxResults = *fc.MaxResults
	}
	if fc.ProxyURL != nil {
		cfg.ProxyURL = *fc.ProxyURL
	}
	if fc.FilterAdult != nil {
		cfg.FilterAdult = *fc.FilterAdult
	}
	if fc.FilterSpam != nil {
		cfg.FilterSpam = *fc.FilterSpam
	}
	return normalizeConfig(cfg), nil
}

func normalizeConfig(cfg Config) Config {
	if cfg.ConfigDir != "" {
		if strings.TrimSpace(cfg.DBPath) == "" {
			cfg.DBPath = filepath.Join(cfg.ConfigDir, "search.sqlite")
		}
		if strings.TrimSpace(cfg.PluginDir) == "" {
			cfg.PluginDir = filepath.Join(cfg.ConfigDir, "search-plugins")
		}
	}
	if cfg.Samplers <= 0 || cfg.MetaWorkers <= 0 || cfg.FeedWorkers <= 0 {
		hw := detectHardware()
		samplers, metaWorkers, feedWorkers := deriveResourceDefaults(hw.CPUs, hw.MemoryBytes)
		if cfg.Samplers <= 0 {
			cfg.Samplers = samplers
		}
		if cfg.MetaWorkers <= 0 {
			cfg.MetaWorkers = metaWorkers
		}
		if cfg.FeedWorkers <= 0 {
			cfg.FeedWorkers = feedWorkers
		}
	}
	if cfg.MetaTimeout <= 0 {
		cfg.MetaTimeout = 45 * time.Second
	}
	if cfg.MaxFiles <= 0 {
		cfg.MaxFiles = 50
	}
	if cfg.FeedInterval <= 0 {
		cfg.FeedInterval = 30 * time.Minute
	}
	if cfg.FeedMetaTimeout <= 0 {
		cfg.FeedMetaTimeout = 90 * time.Second
	}
	if cfg.EngineSyncInterval <= 0 {
		cfg.EngineSyncInterval = 15 * time.Second
	}
	if cfg.PluginTimeout <= 0 {
		cfg.PluginTimeout = 10 * time.Second
	}
	if cfg.PluginMaxResults <= 0 {
		cfg.PluginMaxResults = 200
	}
	if cfg.SearchTimeout <= 0 {
		cfg.SearchTimeout = 15 * time.Second
	}
	if cfg.MaxResults <= 0 {
		cfg.MaxResults = 200
	}
	return cfg
}
