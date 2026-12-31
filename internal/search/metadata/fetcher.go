// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package metadata 用有界 worker 池为发现的 infohash 抓取种子元信息（BEP 9），
// 不下载任何载荷数据。
package metadata

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	pp "github.com/anacrolix/torrent/peer_protocol"
	"github.com/anacrolix/torrent/storage"
	"github.com/anacrolix/torrent/storage/disabled"
)

// File 是种子内单个文件的路径与大小。
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Record 是一个种子的提取元数据。
type Record struct {
	InfoHash  string
	Name      string
	TotalSize int64
	FileCount int
	Files     []File
}

// Config 控制抓取器。
type Config struct {
	// Workers 是抓取 worker 数量，同时限制客户端内并发活跃的种子数。
	Workers int
	// Timeout 是等待单个种子 info 的超时。
	Timeout time.Duration
	// MaxFiles 限制每个种子保留的文件条目数。
	MaxFiles int
	// Trackers 附加到每个磁力链接的 announce URL。
	Trackers []string
	// Logger，nil 使用 log.Default()。
	Logger *log.Logger
}

// Fetcher 消费 infohash 并报告成功抓取到的元数据。
type Fetcher struct {
	cfg          Config
	client       *torrent.Client
	logger       *log.Logger
	magnetSuffix string

	wg     sync.WaitGroup
	cancel context.CancelFunc

	mu       sync.Mutex
	fetched  int64
	timedOut int64
	failed   int64
}

// NewFetcher 创建带独立 torrent 客户端的抓取器；客户端使用禁用存储并在
// 添加每个种子前关闭载荷传输。
func NewFetcher(cfg Config) (*Fetcher, error) {
	if cfg.Workers <= 0 {
		cfg.Workers = 16
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 45 * time.Second
	}
	if cfg.MaxFiles <= 0 {
		cfg.MaxFiles = 50
	}
	logger := cfg.Logger
	if logger == nil {
		logger = log.Default()
	}
	tc := metadataClientConfig()
	client, err := torrent.NewClient(tc)
	if err != nil {
		return nil, fmt.Errorf("torrent client: %w", err)
	}
	return &Fetcher{
		cfg:          cfg,
		client:       client,
		logger:       logger,
		magnetSuffix: magnetTrackerParams(cfg.Trackers),
	}, nil
}

func magnetTrackerParams(trackers []string) string {
	var b strings.Builder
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

// Run 启动 worker 池，消费来自 in 的 hex infohash，直到 in 关闭或抓取器关闭。
// onRecord 由 worker goroutine 调用。
func (f *Fetcher) Run(ctx context.Context, in <-chan string, onRecord func(Record)) {
	ctx, f.cancel = context.WithCancel(ctx)
	for i := 0; i < f.cfg.Workers; i++ {
		f.wg.Add(1)
		go f.worker(ctx, in, onRecord)
	}
}

func (f *Fetcher) worker(ctx context.Context, in <-chan string, onRecord func(Record)) {
	defer f.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case hexHash, ok := <-in:
			if !ok {
				return
			}
			if rec, ok := f.fetch(ctx, hexHash); ok {
				onRecord(rec)
			}
		}
	}
}

func (f *Fetcher) fetch(ctx context.Context, hexHash string) (Record, bool) {
	rec := Record{InfoHash: hexHash}
	// AddMagnet 对全零或畸形 infohash 会 panic 而不是返回错误；这里做最后
	// 一道校验，避免 worker panic 拖垮整个进程。
	if !validInfohash(hexHash) {
		f.count(&f.failed)
		return rec, false
	}
	spec, err := torrent.TorrentSpecFromMagnetUri("magnet:?xt=urn:btih:" + hexHash + f.magnetSuffix)
	if err != nil {
		f.count(&f.failed)
		return rec, false
	}
	spec.DisallowDataDownload = true
	spec.DisallowDataUpload = true
	spec.DisableInitialPieceCheck = true
	t, _, err := f.client.AddTorrentSpec(spec)
	if err != nil {
		f.count(&f.failed)
		return rec, false
	}
	defer t.Drop()

	select {
	case <-t.GotInfo():
	case <-time.After(f.cfg.Timeout):
		f.count(&f.timedOut)
		return rec, false
	case <-ctx.Done():
		return rec, false
	}

	info := t.Info()
	if info == nil {
		f.count(&f.failed)
		return rec, false
	}
	rec.Name = info.BestName()
	rec.TotalSize = info.TotalLength()
	files := info.UpvertedFiles()
	rec.FileCount = len(files)
	if n := len(files); n > f.cfg.MaxFiles {
		files = files[:f.cfg.MaxFiles]
	}
	for _, fi := range files {
		rec.Files = append(rec.Files, File{
			Path: fi.DisplayPath(info),
			Size: fi.Length,
		})
	}
	f.count(&f.fetched)
	return rec, true
}

// ParseTorrent 从 .torrent 字节中解析索引所需的元数据。maxFiles > 0 时
// 只保留前 maxFiles 个文件条目，FileCount 仍记录完整文件数。
func ParseTorrent(data []byte, maxFiles int) (Record, error) {
	if len(data) == 0 {
		return Record{}, errors.New("metadata: empty torrent data")
	}
	mi, err := metainfo.Load(bytes.NewReader(data))
	if err != nil {
		return Record{}, fmt.Errorf("metadata: parse torrent: %w", err)
	}
	info, err := mi.UnmarshalInfo()
	if err != nil {
		return Record{}, fmt.Errorf("metadata: decode torrent info: %w", err)
	}
	hash := strings.ToLower(mi.HashInfoBytes().HexString())
	if !validInfohash(hash) {
		return Record{}, errors.New("metadata: torrent has an invalid infohash")
	}
	rec := Record{
		InfoHash:  hash,
		Name:      strings.TrimSpace(info.BestName()),
		TotalSize: info.TotalLength(),
	}
	if rec.Name == "" {
		rec.Name = hash
	}
	files := info.UpvertedFiles()
	rec.FileCount = len(files)
	if maxFiles > 0 && len(files) > maxFiles {
		files = files[:maxFiles]
	}
	rec.Files = make([]File, 0, len(files))
	for _, fi := range files {
		rec.Files = append(rec.Files, File{
			Path: fi.DisplayPath(&info),
			Size: fi.Length,
		})
	}
	return rec, nil
}

// validInfohash 报告 s 是否是 40 位非全零 hex infohash。
func validInfohash(s string) bool {
	if len(s) != 40 {
		return false
	}
	zero := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
		if c != '0' {
			zero = false
		}
	}
	return !zero
}

func (f *Fetcher) count(p *int64) {
	f.mu.Lock()
	*p++
	f.mu.Unlock()
}

// Stats 返回成功/超时/失败计数器。
func (f *Fetcher) Stats() (fetched, timedOut, failed int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetched, f.timedOut, f.failed
}

// Close 停止 worker 并关闭 torrent 客户端。
func (f *Fetcher) Close() {
	if f.cancel != nil {
		f.cancel()
	}
	f.wg.Wait()
	f.client.Close()
}

// metadataClientConfig 绝不打开不可信 peer 提供的载荷路径。
func metadataClientConfig() *torrent.ClientConfig {
	tc := torrent.NewDefaultClientConfig()
	tc.ListenPort = 0
	tc.NoUpload = true
	tc.Seed = false
	tc.NoDefaultPortForwarding = true
	tc.DefaultStorage = metadataStorage{}
	tc.Callbacks.ReadMessage = ignorePayloadAvailability
	return tc
}

// 某些版本可能把越界的 pre-metadata bitfield 计为完整 peer，随后截断
// bitfield 时相对可用性失衡并导致 Drop panic。BEP 9 不需要载荷可用性，
// 在库更新 piece 计数前丢弃这些消息；扩展消息与控制消息保持不变。
func ignorePayloadAvailability(_ *torrent.PeerConn, msg *pp.Message) {
	switch msg.Type {
	case pp.Have, pp.Bitfield, pp.HaveAll, pp.HaveNone, pp.AllowedFast, pp.Suggest:
		msg.Keepalive = true
	}
}

type metadataStorage struct{}

func (metadataStorage) OpenTorrent(context.Context, *metainfo.Info, metainfo.Hash) (storage.TorrentImpl, error) {
	return storage.TorrentImpl{Piece: func(metainfo.Piece) storage.PieceImpl {
		return disabled.Piece{}
	}}, nil
}
