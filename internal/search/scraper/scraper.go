// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package scraper 在抓取元数据前按做种规模给发现的 infohash 排序。
//
// 发现量远大于抓取池吞吐，BEP 15 UDP scrape 一次可查询约 70 个 infohash
// 的做种数，因此每个发现的 hash 先做 scrape 再按做种数排队；零做种 hash
// 排优先级 0，空闲时仍会被抓取。
package scraper

import (
	"context"
	"encoding/hex"
	"fmt"
	"log"
	"net/url"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anacrolix/torrent/tracker/udp"
)

const (
	defaultQueueCap  = 1 << 14
	defaultBatchMax  = 70 // BEP 15 单包上限约 74，留余量
	defaultBatchWait = 2 * time.Second
	defaultTimeout   = 10 * time.Second

	scrapeWorkers  = 8
	batchQueueSize = 16
)

// Config 控制 scraper。
type Config struct {
	// Trackers 是 udp:// announce URL 列表；非 UDP 条目跳过。
	Trackers []string
	// QueueCap 限制优先队列大小；溢出淘汰做种数最低的条目。
	QueueCap int
	// BatchMax 是单次 scrape 请求打包的 infohash 上限。
	BatchMax int
	// BatchWait 是未满批次的最长等待时间。
	BatchWait time.Duration
	// Timeout 是对单个 tracker 的一次批次抓取预算。
	Timeout time.Duration
	// Logger，nil 使用 log.Default()。
	Logger *log.Logger
}

// Stats 是 scraper 活动快照。
type Stats struct {
	QueueLen   int   // 等待抓取槽位的 hash 数
	Scraped    int64 // 已 scrape 的 hash 数
	Seeded     int64 // 其中至少有一个做种者的 hash 数
	ScrapeErrs int64 // 失败的 tracker 请求数（按 tracker、批次计）
	Dropped    int64 // 因所有 scrape worker 繁忙而丢弃的 hash 数
	Evicted    int64 // 因队列满被淘汰的 hash 数
}

type item struct {
	hash    string
	seeders int32
}

type trackerConn struct {
	host string // "host:port"
	mu   sync.Mutex
	cc   *udp.ConnClient
}

// Scraper 消费发现的 infohash，scrape 后按做种数降序再发出。
type Scraper struct {
	cfg      Config
	trackers []*trackerConn
	logger   *log.Logger

	out      chan string
	wake     chan struct{}
	feedDone chan struct{}

	mu      sync.Mutex
	pending []item

	cancel context.CancelFunc
	wg     sync.WaitGroup

	scraped    atomic.Int64
	seeded     atomic.Int64
	scrapeErrs atomic.Int64
	dropped    atomic.Int64
	evicted    atomic.Int64

	// scrapeTracker 在测试中替换以避免真实网络 I/O。
	scrapeTracker func(ctx context.Context, tc *trackerConn, ihs [][20]byte) ([]int32, error)
}

// New 校验 tracker 列表并构造 scraper；至少需要一个合法 udp:// tracker。
func New(cfg Config) (*Scraper, error) {
	if cfg.QueueCap <= 0 {
		cfg.QueueCap = defaultQueueCap
	}
	if cfg.BatchMax <= 0 || cfg.BatchMax > defaultBatchMax {
		cfg.BatchMax = defaultBatchMax
	}
	if cfg.BatchWait <= 0 {
		cfg.BatchWait = defaultBatchWait
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	logger := cfg.Logger
	if logger == nil {
		logger = log.Default()
	}
	s := &Scraper{
		cfg:           cfg,
		logger:        logger,
		out:           make(chan string),
		wake:          make(chan struct{}, 1),
		feedDone:      make(chan struct{}),
		scrapeTracker: realScrape,
	}
	for _, raw := range cfg.Trackers {
		host, err := trackerHost(raw)
		if err != nil {
			logger.Printf("scraper: skipping tracker %q: %v", raw, err)
			continue
		}
		s.trackers = append(s.trackers, &trackerConn{host: host})
	}
	if len(s.trackers) == 0 {
		return nil, fmt.Errorf("no scrapeable udp trackers in %v", cfg.Trackers)
	}
	return s, nil
}

func trackerHost(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "udp" {
		return "", fmt.Errorf("scheme %q is not scrapeable over BEP 15", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("no host")
	}
	return u.Host, nil
}

// Run 启动流水线消费来自 in 的 hex infohash；重排后的 hash 通过 Out 发出，
// 在 in 关闭或 scraper 关闭时关闭。
func (s *Scraper) Run(ctx context.Context, in <-chan string) {
	ctx, s.cancel = context.WithCancel(ctx)
	batches := make(chan []string, batchQueueSize)
	var feedWG sync.WaitGroup
	feedWG.Add(1)
	go s.collect(ctx, in, batches, &feedWG)
	for i := 0; i < scrapeWorkers; i++ {
		feedWG.Add(1)
		go s.scrapeWorker(ctx, batches, &feedWG)
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		feedWG.Wait()
		close(s.feedDone)
	}()
	s.wg.Add(1)
	go s.pushLoop(ctx)
	s.logger.Printf("scraper: ranking infohashes via %d trackers", len(s.trackers))
}

// Out 返回按优先级排序的 hex infohash 通道。
func (s *Scraper) Out() <-chan string { return s.out }

// Stats 返回计数器快照。
func (s *Scraper) Stats() Stats {
	s.mu.Lock()
	qlen := len(s.pending)
	s.mu.Unlock()
	return Stats{
		QueueLen:   qlen,
		Scraped:    s.scraped.Load(),
		Seeded:     s.seeded.Load(),
		ScrapeErrs: s.scrapeErrs.Load(),
		Dropped:    s.dropped.Load(),
		Evicted:    s.evicted.Load(),
	}
}

// Close 停止流水线并关闭 tracker 连接。
func (s *Scraper) Close() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
	for _, tc := range s.trackers {
		tc.mu.Lock()
		if tc.cc != nil {
			tc.cc.Close()
			tc.cc = nil
		}
		tc.mu.Unlock()
	}
}

func (s *Scraper) collect(ctx context.Context, in <-chan string, batches chan<- []string, wg *sync.WaitGroup) {
	defer wg.Done()
	defer close(batches)
	var batch []string
	timer := time.NewTimer(s.cfg.BatchWait)
	if !timer.Stop() {
		<-timer.C
	}
	flush := func() {
		if len(batch) == 0 {
			return
		}
		select {
		case batches <- batch:
		default:
			s.dropped.Add(int64(len(batch)))
		}
		batch = nil
	}
	for {
		select {
		case <-ctx.Done():
			return
		case h, ok := <-in:
			if !ok {
				flush()
				return
			}
			if len(batch) == 0 {
				timer.Reset(s.cfg.BatchWait)
			}
			batch = append(batch, h)
			if len(batch) >= s.cfg.BatchMax {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				flush()
			}
		case <-timer.C:
			flush()
		}
	}
}

func (s *Scraper) scrapeWorker(ctx context.Context, batches <-chan []string, wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case batch, ok := <-batches:
			if !ok {
				return
			}
			s.scrapeBatch(ctx, batch)
		}
	}
}

func (s *Scraper) scrapeBatch(ctx context.Context, hexes []string) {
	ihs := make([][20]byte, 0, len(hexes))
	kept := make([]string, 0, len(hexes))
	for _, h := range hexes {
		b, err := hex.DecodeString(h)
		if err != nil || len(b) != 20 {
			continue
		}
		var ih [20]byte
		copy(ih[:], b)
		ihs = append(ihs, ih)
		kept = append(kept, h)
	}
	if len(ihs) == 0 {
		return
	}
	best := make([]int32, len(ihs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, tc := range s.trackers {
		wg.Add(1)
		go func(tc *trackerConn) {
			defer wg.Done()
			sctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
			defer cancel()
			res, err := s.scrapeTracker(sctx, tc, ihs)
			if err != nil {
				s.scrapeErrs.Add(1)
				return
			}
			mu.Lock()
			for i, n := range res {
				if i < len(best) && n > best[i] {
					best[i] = n
				}
			}
			mu.Unlock()
		}(tc)
	}
	wg.Wait()

	items := make([]item, len(kept))
	var seededN int64
	for i, h := range kept {
		if best[i] > 0 {
			seededN++
		}
		items[i] = item{hash: h, seeders: best[i]}
	}
	s.scraped.Add(int64(len(kept)))
	s.seeded.Add(seededN)
	s.enqueue(items)
}

func (s *Scraper) enqueue(items []item) {
	s.mu.Lock()
	s.pending = append(s.pending, items...)
	sort.SliceStable(s.pending, func(i, j int) bool {
		return s.pending[i].seeders > s.pending[j].seeders
	})
	if n := len(s.pending); n > s.cfg.QueueCap {
		s.evicted.Add(int64(n - s.cfg.QueueCap))
		s.pending = append([]item(nil), s.pending[:s.cfg.QueueCap]...)
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Scraper) pushLoop(ctx context.Context) {
	defer s.wg.Done()
	defer close(s.out)
	for {
		s.mu.Lock()
		var next string
		ok := len(s.pending) > 0
		if ok {
			next = s.pending[0].hash
			s.pending = s.pending[1:]
		}
		s.mu.Unlock()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
				continue
			case <-s.feedDone:
			}
			s.mu.Lock()
			empty := len(s.pending) == 0
			s.mu.Unlock()
			if empty {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case s.out <- next:
		}
	}
}

func realScrape(ctx context.Context, tc *trackerConn, ihs [][20]byte) ([]int32, error) {
	cc, err := tc.conn()
	if err != nil {
		return nil, err
	}
	resp, err := cc.Client.Scrape(ctx, ihs)
	if err != nil {
		tc.reset(cc)
		return nil, err
	}
	if len(resp) > len(ihs) {
		resp = resp[:len(ihs)]
	}
	out := make([]int32, len(resp))
	for i, r := range resp {
		out[i] = r.Seeders
	}
	return out, nil
}

func (tc *trackerConn) conn() (*udp.ConnClient, error) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if tc.cc != nil {
		return tc.cc, nil
	}
	cc, err := udp.NewConnClient(udp.NewConnClientOpts{Network: "udp", Host: tc.host})
	if err != nil {
		return nil, err
	}
	tc.cc = cc
	return cc, nil
}

func (tc *trackerConn) reset(old *udp.ConnClient) {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	if tc.cc == old {
		old.Close()
		tc.cc = nil
	}
}
