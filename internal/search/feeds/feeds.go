// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package feeds 定时轮询发布站 RSS 馈源，提取 infohash 与发布标题。
//
// 每条馈源条目的 infohash 交给专属的元数据抓取器（不与 DHT 积压抢队列），
// 发布标题写入索引的 alias 字段供搜索匹配；已索引的条目直接补写 alias。
package feeds

import (
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	defaultInterval = 30 * time.Minute
	defaultBuffer   = 1024
	fetchTimeout    = 30 * time.Second
	// retryAfter 是抓取失败后再次入队的等待间隔；maxAttempts 限制总尝试次数。
	retryAfter  = 6 * time.Hour
	maxAttempts = 3
	// forgetAfter 清理长期未在馈源中出现的条目记录，避免内存无限增长。
	forgetAfter = 7 * 24 * time.Hour
	maxBody     = 8 << 20
	browserUA   = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
		"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
)

// keywordDelay 间隔化关键字查询，避免一次轮询对同一站点形成突发请求。
var keywordDelay = 2 * time.Second

// Store 是 feeds 需要的索引存储切片。
type Store interface {
	// SetAlias 为已索引种子写入发布标题，并报告该种子是否存在。
	SetAlias(infoHash, alias string) (bool, error)
}

// Config 调优轮询器；零值使用默认值。
type Config struct {
	// Feeds 是每隔 Interval 轮询的 RSS URL 列表。
	Feeds []string
	// KeywordURL 是带一个 %s 占位符的 RSS 搜索 URL；为空关闭关键字搜索。
	KeywordURL string
	// Keywords 返回当前搜索关键词（nil 表示无）。
	Keywords func() []string
	Interval time.Duration
	// Buffer 是 Out 通道容量。
	Buffer int
	Store  Store
	Logger *log.Logger
	// Client 覆盖 HTTP 客户端（测试用）。
	Client *http.Client
}

// Stats 统计轮询器活动。
type Stats struct {
	Polls   int64 `json:"polls"`
	Items   int64 `json:"items"`   // 带有效 infohash 的馈源条目数
	Queued  int64 `json:"queued"`  // 送入抓取器的 infohash 数
	Aliased int64 `json:"aliased"` // 补写 alias 的已索引种子数
	Errors  int64 `json:"errors"`  // 失败的馈源请求数
	// 专属馈源抓取器的结果，由调用方填充。
	Fetched  int64 `json:"fetched"`
	TimedOut int64 `json:"timed_out"`
}

type entry struct {
	alias    string
	attempts int
	lastTry  time.Time
	lastSeen time.Time
	done     bool
}

// Service 轮询 RSS 馈源。
type Service struct {
	cfg Config
	out chan string

	mu      sync.Mutex
	entries map[string]*entry
	stats   Stats
	now     func() time.Time
}

// New 构造 Service；调用 Run 开始轮询。
func New(cfg Config) *Service {
	if cfg.Interval <= 0 {
		cfg.Interval = defaultInterval
	}
	if cfg.Buffer <= 0 {
		cfg.Buffer = defaultBuffer
	}
	if cfg.Logger == nil {
		cfg.Logger = log.Default()
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: fetchTimeout}
	}
	return &Service{
		cfg:     cfg,
		out:     make(chan string, cfg.Buffer),
		entries: make(map[string]*entry),
		now:     time.Now,
	}
}

// Out 返回待抓取元数据的 hex infohash 通道。
func (s *Service) Out() <-chan string { return s.out }

// Alias 返回 infoHash 对应的馈源标题，未出现于馈源时返回空串。
func (s *Service) Alias(infoHash string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.entries[infoHash]; ok {
		return e.alias
	}
	return ""
}

// Stats 返回计数器快照。
func (s *Service) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}

// Run 立即轮询一次，之后每隔 Interval 轮询直到 ctx 结束。
func (s *Service) Run(ctx context.Context) {
	s.Poll(ctx)
	t := time.NewTicker(s.cfg.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Poll(ctx)
		}
	}
}

// Poll 执行一次轮询（导出供测试使用）。
func (s *Service) Poll(ctx context.Context) {
	urls := append([]string(nil), s.cfg.Feeds...)
	if s.cfg.KeywordURL != "" && s.cfg.Keywords != nil {
		for _, kw := range s.cfg.Keywords() {
			if kw = strings.TrimSpace(kw); kw != "" {
				urls = append(urls, fmt.Sprintf(s.cfg.KeywordURL, url.QueryEscape(kw)))
			}
		}
	}
	for i, u := range urls {
		if i >= len(s.cfg.Feeds) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(keywordDelay):
			}
		}
		items, err := s.fetch(ctx, u)
		if err != nil {
			s.cfg.Logger.Printf("feeds: %s: %v", u, err)
			s.mu.Lock()
			s.stats.Errors++
			s.mu.Unlock()
			continue
		}
		for _, it := range items {
			s.handle(it)
		}
	}
	s.mu.Lock()
	s.stats.Polls++
	cutoff := s.now().Add(-forgetAfter)
	for h, e := range s.entries {
		if e.lastSeen.Before(cutoff) {
			delete(s.entries, h)
		}
	}
	s.mu.Unlock()
}

// handle 处理一条馈源条目：已索引的直接补写 alias，否则排队抓取。
func (s *Service) handle(it Item) {
	now := s.now()
	s.mu.Lock()
	s.stats.Items++
	e, ok := s.entries[it.InfoHash]
	if !ok {
		e = &entry{}
		s.entries[it.InfoHash] = e
	}
	e.lastSeen = now
	if e.alias == "" {
		e.alias = it.Title
	}
	if e.done {
		s.mu.Unlock()
		return
	}
	alias := e.alias
	s.mu.Unlock()

	// Store 调用不持锁：抓取回调读取 Alias 时不能排在 SQLite 之后等待。
	if exists, err := s.cfg.Store.SetAlias(it.InfoHash, alias); err != nil {
		s.cfg.Logger.Printf("feeds: set alias %s: %v", it.InfoHash, err)
		return
	} else if exists {
		s.mu.Lock()
		e.done = true
		s.stats.Aliased++
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if e.attempts >= maxAttempts || (e.attempts > 0 && now.Sub(e.lastTry) < retryAfter) {
		return
	}
	select {
	case s.out <- it.InfoHash:
		e.attempts++
		e.lastTry = now
		s.stats.Queued++
	default:
		// 抓取器队列已满：不消耗尝试次数，下次轮询再送。
	}
}

// Item 是一条带可用 infohash 的馈源条目。
type Item struct {
	InfoHash string // 小写 hex
	Title    string
}

func (s *Service) fetch(ctx context.Context, u string) ([]Item, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUA)
	resp, err := s.cfg.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("response body exceeds %d bytes", maxBody)
	}
	return Parse(body)
}

type rssItem struct {
	Title     string `xml:"title"`
	Link      string `xml:"link"`
	Enclosure struct {
		URL string `xml:"url,attr"`
	} `xml:"enclosure"`
	// Nyaa 的命名空间标签 <nyaa:infoHash>；encoding/xml 按本地名匹配。
	InfoHash string `xml:"infoHash"`
}

// Parse 从 RSS 文档提取条目。infohash 优先取 <nyaa:infoHash>，否则从
// enclosure 或 link 中的 magnet 链接提取（dmhy 使用 base32 btih）。
func Parse(body []byte) ([]Item, error) {
	var doc struct {
		Items []rssItem `xml:"channel>item"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("decode rss: %w", err)
	}
	var items []Item
	for _, ri := range doc.Items {
		h := normalizeHash(ri.InfoHash)
		if h == "" {
			h = magnetHash(ri.Enclosure.URL)
		}
		if h == "" {
			h = magnetHash(ri.Link)
		}
		title := strings.Join(strings.Fields(ri.Title), " ")
		if h == "" || title == "" {
			continue
		}
		items = append(items, Item{InfoHash: h, Title: title})
	}
	return items, nil
}

var btihRe = regexp.MustCompile(`(?i)urn:btih:([0-9a-z]+)`)

func magnetHash(s string) string {
	m := btihRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return normalizeHash(m[1])
}

// normalizeHash 接受 40 位 hex 或 32 位 base32 infohash，返回小写 hex；
// 两者都不是时返回空串。
func normalizeHash(s string) string {
	s = strings.TrimSpace(s)
	switch len(s) {
	case 40:
		if _, err := hex.DecodeString(s); err == nil {
			return strings.ToLower(s)
		}
	case 32:
		if b, err := base32.StdEncoding.DecodeString(strings.ToUpper(s)); err == nil {
			return hex.EncodeToString(b)
		}
	}
	return ""
}
