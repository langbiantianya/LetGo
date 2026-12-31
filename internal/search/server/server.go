// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package server 编排搜索子进程的流水线：DHT 爬虫 → scrape 排序 → 元数据
// 抓取 → SQLite 索引，RSS 馈源 → 专属元数据抓取 → 索引，以及本地索引与
// Lua 插件的并发搜索聚合、内部 HTTP JSON 服务与统计输出。
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"letgo/internal/api"
	"letgo/internal/search/crawler"
	"letgo/internal/search/enginesync"
	"letgo/internal/search/feeds"
	"letgo/internal/search/filter"
	"letgo/internal/search/metadata"
	"letgo/internal/search/plugin"
	"letgo/internal/search/scraper"
	"letgo/internal/search/store"
)

// Service 是搜索子进程的业务核心。
type Service struct {
	cfg     Config
	logger  *log.Logger
	st      *store.Store
	plugins *plugin.Manager

	startMu        sync.Mutex
	rootCtx        context.Context
	rootCancel     context.CancelFunc
	crawler        *crawler.Crawler
	scraper        *scraper.Scraper
	fetcher        *metadata.Fetcher
	feedSvc        *feeds.Service
	feedFetcher    *metadata.Fetcher
	feedDone       chan struct{}
	engineSync     *enginesync.Syncer
	engineSyncDone chan struct{}
	started        bool

	closeOnce sync.Once
	closed    atomic.Bool

	filterAdult atomic.Bool
	filterSpam  atomic.Bool

	searchCount  atomic.Int64
	searchErrors atomic.Int64
}

// New 打开索引库并构造服务；后台流水线由 Start 启动。
func New(cfg Config, logger *log.Logger) (*Service, error) {
	cfg = normalizeConfig(cfg)
	if logger == nil {
		logger = log.Default()
	}
	if cfg.DBPath == "" {
		return nil, fmt.Errorf("search: 配置目录与数据库路径均为空")
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("search store: %w", err)
	}
	pmCfg := plugin.Config{
		Dir:        cfg.PluginDir,
		Timeout:    cfg.PluginTimeout,
		MaxResults: cfg.PluginMaxResults,
		Logger:     logger,
	}
	if cfg.ProxyURL != "" {
		u, err := url.Parse(cfg.ProxyURL)
		if err != nil {
			st.Close()
			return nil, fmt.Errorf("search: invalid proxy_url: %w", err)
		}
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = http.ProxyURL(u)
		pmCfg.HTTPClient = &http.Client{Transport: tr}
	}
	svc := &Service{
		cfg:     cfg,
		logger:  logger,
		st:      st,
		plugins: plugin.NewManager(pmCfg),
		engineSync: enginesync.New(enginesync.Config{
			ConfigDir: cfg.ConfigDir,
			MaxFiles:  cfg.MaxFiles,
			Logger:    logger,
		}),
	}
	svc.filterAdult.Store(cfg.FilterAdult)
	svc.filterSpam.Store(cfg.FilterSpam)
	return svc, nil
}

// Config 返回生效配置。
func (s *Service) Config() Config { return s.cfg }

// SetFilter 热更新成人/垃圾入库过滤开关（只影响之后的入库记录）。
func (s *Service) SetFilter(adult, spam bool) {
	s.filterAdult.Store(adult)
	s.filterSpam.Store(spam)
}

// Filter 返回当前的成人/垃圾过滤开关。
func (s *Service) Filter() (adult, spam bool) {
	return s.filterAdult.Load(), s.filterSpam.Load()
}

// Store 暴露索引存储（测试与内部使用）。
func (s *Service) Store() *store.Store { return s.st }

// Plugins 暴露插件运行时（测试与 reload 接口使用）。
func (s *Service) Plugins() *plugin.Manager { return s.plugins }

// Start 启动爬虫、scrape、元数据抓取与 RSS 馈源采集。
func (s *Service) Start(ctx context.Context) error {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if s.started {
		return nil
	}
	rootCtx, cancel := context.WithCancel(ctx)
	s.rootCtx = rootCtx
	s.rootCancel = cancel

	cr, err := crawler.Start(crawler.Config{
		Port:     s.cfg.DHTPort,
		Enabled:  s.cfg.CrawlerEnabled,
		Samplers: s.cfg.Samplers,
		Logger:   s.logger,
	})
	if err != nil {
		cancel()
		return fmt.Errorf("crawler: %w", err)
	}
	s.crawler = cr

	var feed <-chan string
	if s.cfg.CrawlerEnabled {
		feed = cr.Infohashes()
		if s.cfg.ScrapeEnabled && len(s.cfg.Trackers) > 0 {
			scr, err := scraper.New(scraper.Config{
				Trackers: s.cfg.Trackers,
				Logger:   s.logger,
			})
			if err != nil {
				s.logger.Printf("search: scraper disabled: %v", err)
			} else {
				s.scraper = scr
				scr.Run(rootCtx, feed)
				feed = scr.Out()
			}
		}
	}

	fetcher, err := metadata.NewFetcher(metadata.Config{
		Workers:  s.cfg.MetaWorkers,
		Timeout:  s.cfg.MetaTimeout,
		MaxFiles: s.cfg.MaxFiles,
		Trackers: s.cfg.Trackers,
		Logger:   s.logger,
	})
	if err != nil {
		s.stopLocked()
		return fmt.Errorf("metadata: %w", err)
	}
	s.fetcher = fetcher

	if s.cfg.FeedsEnabled {
		keywords := append([]string(nil), s.cfg.FeedKeywords...)
		feedSvc := feeds.New(feeds.Config{
			Feeds:      append([]string(nil), s.cfg.Feeds...),
			KeywordURL: s.cfg.FeedKeywordURL,
			Keywords: func() []string {
				return keywords
			},
			Interval: s.cfg.FeedInterval,
			Store:    s.st,
			Logger:   s.logger,
		})
		s.feedSvc = feedSvc
		feedFetcher, err := metadata.NewFetcher(metadata.Config{
			Workers:  s.cfg.FeedWorkers,
			Timeout:  s.cfg.FeedMetaTimeout,
			MaxFiles: s.cfg.MaxFiles,
			Trackers: s.cfg.Trackers,
			Logger:   s.logger,
		})
		if err != nil {
			s.stopLocked()
			return fmt.Errorf("feeds metadata: %w", err)
		}
		s.feedFetcher = feedFetcher
		feedFetcher.Run(rootCtx, feedSvc.Out(), s.onRecord)
		done := make(chan struct{})
		s.feedDone = done
		go func() {
			defer close(done)
			feedSvc.Run(rootCtx)
		}()
	}

	fetcher.Run(rootCtx, feed, s.onRecord)
	if s.cfg.EngineSyncEnabled {
		done := make(chan struct{})
		s.engineSyncDone = done
		go func() {
			defer close(done)
			s.runEngineSync(rootCtx)
		}()
	}
	s.started = true
	s.logger.Printf("search: pipeline started (crawler=%v scrape=%v feeds=%v engine_sync=%v plugins=%s)",
		s.cfg.CrawlerEnabled, s.scraper != nil, s.cfg.FeedsEnabled, s.cfg.EngineSyncEnabled, s.cfg.PluginDir)
	return nil
}

func (s *Service) onRecord(rec metadata.Record) {
	alias := ""
	if s.feedSvc != nil {
		alias = s.feedSvc.Alias(rec.InfoHash)
	}
	adult := s.filterAdult.Load()
	spam := s.filterSpam.Load()
	if adult || spam {
		ff := make([]filter.File, 0, len(rec.Files))
		for _, f := range rec.Files {
			ff = append(ff, filter.File{Path: f.Path, Size: f.Size})
		}
		res := filter.Check(rec.Name, ff, rec.TotalSize)
		if alias != "" && (!adult || !res.Adult) && (!spam || !res.Spam) {
			// RSS 发布标题是搜索展示名，也要过一遍（无文件列表与体积信息）。
			ar := filter.Check(alias, nil, rec.TotalSize)
			res.Adult = res.Adult || ar.Adult
			res.Spam = res.Spam || ar.Spam
		}
		if adult && res.Adult {
			_ = s.st.IncrStat("adult_filtered", 1)
			return
		}
		if spam && res.Spam {
			_ = s.st.IncrStat("spam_filtered", 1)
			return
		}
	}
	files := make([]store.File, 0, len(rec.Files))
	for _, f := range rec.Files {
		files = append(files, store.File{Path: f.Path, Size: f.Size})
	}
	if err := s.st.Upsert(store.Torrent{
		InfoHash:  rec.InfoHash,
		Name:      rec.Name,
		TotalSize: rec.TotalSize,
		FileCount: rec.FileCount,
		Files:     files,
		CreatedAt: time.Now().Unix(),
		Alias:     alias,
	}); err != nil {
		s.logger.Printf("search: store upsert: %v", err)
		return
	}
	_ = s.st.IncrStat("fetched", 1)
}

func (s *Service) runEngineSync(ctx context.Context) {
	interval := s.cfg.EngineSyncInterval
	if interval <= 0 {
		interval = 15 * time.Second
	}
	lastErr := ""
	s.syncEngineLogged(ctx, &lastErr)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.syncEngineLogged(ctx, &lastErr)
		}
	}
}

func (s *Service) syncEngineLogged(ctx context.Context, lastErr *string) {
	_, err := s.SyncEngine(ctx)
	if err == nil {
		*lastErr = ""
		return
	}
	if ctx.Err() != nil || errors.Is(err, enginesync.ErrEngineNotRunning) {
		if errors.Is(err, enginesync.ErrEngineNotRunning) {
			*lastErr = ""
		}
		return
	}
	msg := err.Error()
	if msg != *lastErr {
		s.logger.Printf("search: engine sync: %v", err)
		*lastErr = msg
	}
}

// SyncEngine 执行一次下载引擎元数据同步并写入本地索引。下载引擎的 BT
// 任务属于用户自己的任务，不经过成人/垃圾入库过滤。
func (s *Service) SyncEngine(ctx context.Context) (enginesync.Result, error) {
	if !s.cfg.EngineSyncEnabled || s.engineSync == nil {
		return enginesync.Result{}, nil
	}
	res, syncErr := s.engineSync.Sync(ctx)
	if len(res.Items) == 0 {
		return res, syncErr
	}
	now := time.Now().Unix()
	var firstErr error
	for _, item := range res.Items {
		rec := item.Record
		files := make([]store.File, 0, len(rec.Files))
		for _, f := range rec.Files {
			files = append(files, store.File{Path: f.Path, Size: f.Size})
		}
		createdAt := item.CreatedAt.Unix()
		if createdAt <= 0 {
			createdAt = now
		}
		if err := s.st.UpsertEngine(store.Torrent{
			InfoHash:  strings.ToLower(rec.InfoHash),
			Name:      rec.Name,
			TotalSize: rec.TotalSize,
			FileCount: rec.FileCount,
			Files:     files,
			CreatedAt: createdAt,
		}); err != nil {
			s.logger.Printf("search: engine sync upsert: %v", err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		_ = s.st.IncrStat("engine_synced", 1)
	}
	if syncErr != nil {
		return res, syncErr
	}
	return res, firstErr
}

// Close 停止 HTTP 之外的流水线组件并关闭索引库。
func (s *Service) Close() error {
	var err error
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		s.startMu.Lock()
		s.stopLocked()
		s.startMu.Unlock()
		if s.st != nil {
			err = s.st.Close()
		}
	})
	return err
}

func (s *Service) stopLocked() {
	if s.rootCancel != nil {
		s.rootCancel()
	}
	if s.feedDone != nil {
		select {
		case <-s.feedDone:
		case <-time.After(2 * time.Second):
		}
		s.feedDone = nil
	}
	if s.engineSyncDone != nil {
		select {
		case <-s.engineSyncDone:
		case <-time.After(2 * time.Second):
		}
		s.engineSyncDone = nil
	}
	if s.crawler != nil {
		s.crawler.Close()
		s.crawler = nil
	}
	if s.scraper != nil {
		s.scraper.Close()
		s.scraper = nil
	}
	if s.fetcher != nil {
		s.fetcher.Close()
		s.fetcher = nil
	}
	if s.feedFetcher != nil {
		s.feedFetcher.Close()
		s.feedFetcher = nil
	}
	s.feedSvc = nil
	s.started = false
}

// Search 聚合本地索引与所有 Lua 插件的结果。
//
// category == 0 时同时查询本地索引与插件；category != 0 时只查询插件。
// 结果按大写 infohash 去重，保留做种数更高者（相同则保留 added 更新者），
// 并按 seeders 降序、added 降序排序。
func (s *Service) Search(ctx context.Context, query string, category, page, pageSize int) ([]api.TorrentSearchItem, error) {
	s.searchCount.Add(1)
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = s.cfg.MaxResults
	}
	if pageSize > s.cfg.MaxResults {
		pageSize = s.cfg.MaxResults
	}
	ctx, cancel := context.WithTimeout(ctx, s.cfg.SearchTimeout)
	defer cancel()

	out := make([]api.TorrentSearchItem, 0, pageSize)
	if category == 0 {
		local, _, err := s.st.Search(ctx, query, page, pageSize)
		if err != nil {
			s.searchErrors.Add(1)
			return nil, fmt.Errorf("search local index: %w", err)
		}
		for _, t := range local {
			hash := strings.ToUpper(t.InfoHash)
			name := strings.TrimSpace(t.Name)
			if name == "" {
				name = hash
			}
			out = append(out, api.TorrentSearchItem{
				InfoHash: hash,
				Name:     name,
				Magnet:   buildMagnet(hash, name, s.cfg.Trackers),
				Size:     t.TotalSize,
				Seeders:  0,
				Leechers: 0,
				Added:    t.CreatedAt,
				Category: 0,
				Status:   "",
				NumFiles: t.FileCount,
				Source:   "dht",
			})
		}
	}

	for _, oc := range s.plugins.SearchAll(ctx, query, category, page) {
		if oc.Err != nil {
			continue
		}
		source := strings.TrimSpace(oc.Source)
		if source == "" {
			source = oc.ID
		}
		for _, r := range oc.Items {
			hash := strings.ToUpper(strings.TrimSpace(r.InfoHash))
			name := strings.TrimSpace(r.Name)
			if name == "" {
				name = hash
			}
			out = append(out, api.TorrentSearchItem{
				InfoHash: hash,
				Name:     name,
				Magnet:   buildMagnet(hash, name, s.cfg.Trackers),
				Size:     r.Size,
				Seeders:  r.Seeders,
				Leechers: r.Leechers,
				Added:    r.Added,
				Category: r.Category,
				Status:   r.Status,
				NumFiles: r.NumFiles,
				Source:   source,
			})
		}
	}

	merged := mergeAndSort(out, s.cfg.MaxResults)
	if len(merged) > pageSize {
		merged = merged[:pageSize]
	}
	return merged, nil
}

func mergeAndSort(items []api.TorrentSearchItem, max int) []api.TorrentSearchItem {
	seen := make(map[string]int, len(items))
	merged := make([]api.TorrentSearchItem, 0, len(items))
	for _, it := range items {
		hash := strings.ToUpper(strings.TrimSpace(it.InfoHash))
		if hash == "" {
			continue
		}
		it.InfoHash = hash
		if idx, ok := seen[hash]; ok {
			cur := merged[idx]
			if it.Seeders > cur.Seeders || (it.Seeders == cur.Seeders && it.Added > cur.Added) {
				merged[idx] = it
			}
			continue
		}
		seen[hash] = len(merged)
		merged = append(merged, it)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Seeders != merged[j].Seeders {
			return merged[i].Seeders > merged[j].Seeders
		}
		return merged[i].Added > merged[j].Added
	})
	if max > 0 && len(merged) > max {
		merged = merged[:max]
	}
	return merged
}

func buildMagnet(infoHash, name string, trackers []string) string {
	var b strings.Builder
	b.WriteString("magnet:?xt=urn:btih:")
	b.WriteString(infoHash)
	if name != "" {
		b.WriteString("&dn=")
		b.WriteString(url.QueryEscape(name))
	}
	for _, tr := range trackers {
		tr = strings.TrimSpace(tr)
		if tr == "" {
			continue
		}
		b.WriteString("&tr=")
		b.WriteString(url.QueryEscape(tr))
	}
	return b.String()
}

// CrawlerStats 是 /internal/stats 里的爬虫区块。
type CrawlerStats struct {
	Enabled   bool  `json:"enabled"`
	Seen      int64 `json:"seen"`
	Nodes     int   `json:"nodes"`
	Queued    int   `json:"queued"`
	Sampled   int64 `json:"sampled"`
	SampleErr int64 `json:"sample_err"`
	Harvested int64 `json:"harvested"`
}

// ScraperStats 是 /internal/stats 里的 scraper 区块。
type ScraperStats struct {
	Queue      int   `json:"queue"`
	Scraped    int64 `json:"scraped"`
	Seeded     int64 `json:"seeded"`
	ScrapeErrs int64 `json:"scrape_errs"`
	Dropped    int64 `json:"dropped"`
	Evicted    int64 `json:"evicted"`
}

// IndexStats 是 /internal/stats 里的索引区块。
type IndexStats struct {
	Count    int              `json:"count"`
	Counters map[string]int64 `json:"counters"`
}

// SearchServiceStats 是 /internal/stats 里的搜索调用区块。
type SearchServiceStats struct {
	Requests int64 `json:"requests"`
	Errors   int64 `json:"errors"`
}

// Stats 是搜索子进程全部运行统计。
type Stats struct {
	Index      IndexStats         `json:"index"`
	Crawler    CrawlerStats       `json:"crawler"`
	Scraper    *ScraperStats      `json:"scraper,omitempty"`
	Feeds      *feeds.Stats       `json:"feeds,omitempty"`
	Plugins    plugin.Stats       `json:"plugins"`
	Search     SearchServiceStats `json:"search"`
	EngineSync *enginesync.Stats  `json:"engine_sync,omitempty"`
}

// Stats 返回当前统计快照。
func (s *Service) Stats(ctx context.Context) Stats {
	var st Stats
	st.Index.Counters = map[string]int64{}
	if n, err := s.st.Count(ctx); err == nil {
		st.Index.Count = n
	}
	if counters, err := s.st.Stats(ctx); err == nil {
		st.Index.Counters = counters
	}

	s.startMu.Lock()
	cr := s.crawler
	scr := s.scraper
	fs := s.feedSvc
	ff := s.feedFetcher
	s.startMu.Unlock()

	if cr != nil {
		cs := cr.Stats()
		st.Crawler = CrawlerStats{
			Enabled:   cr.Enabled(),
			Seen:      int64(cr.SeenCount()),
			Nodes:     cs.Nodes,
			Queued:    cs.Queued,
			Sampled:   cs.Sampled,
			SampleErr: cs.SampleErr,
			Harvested: cs.Harvested,
		}
	}
	if scr != nil {
		ss := scr.Stats()
		st.Scraper = &ScraperStats{
			Queue:      ss.QueueLen,
			Scraped:    ss.Scraped,
			Seeded:     ss.Seeded,
			ScrapeErrs: ss.ScrapeErrs,
			Dropped:    ss.Dropped,
			Evicted:    ss.Evicted,
		}
	}
	if fs != nil {
		fsStats := fs.Stats()
		if ff != nil {
			fsStats.Fetched, fsStats.TimedOut, _ = ff.Stats()
		}
		st.Feeds = &fsStats
	}
	st.Plugins = s.plugins.Stats()
	st.Search = SearchServiceStats{
		Requests: s.searchCount.Load(),
		Errors:   s.searchErrors.Load(),
	}
	if s.engineSync != nil {
		es := s.engineSync.Stats()
		es.Enabled = s.cfg.EngineSyncEnabled
		st.EngineSync = &es
	}
	return st
}
