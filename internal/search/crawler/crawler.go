// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package crawler 运行 DHT 节点：被动观察 get_peers / announce_peer 与
// BEP 51 sample_infohashes 流量发现 infohash，并主动向已知节点查询以
// 扩大覆盖面。
package crawler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/int160"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/torrent/metainfo"
)

// bootstrapNodes 是众所周知的公共 DHT 引导节点。
var bootstrapNodes = []string{
	"router.bittorrent.com:6881",
	"router.utorrent.com:6881",
	"dht.transmissionbt.com:6881",
	"dht.aelitis.com:6881",
	"dht.libtorrent.org:25401",
}

const (
	seenCapacity  = 1 << 18 // 记住约 26 万个 infohash 用于去重
	knownCapacity = 256     // 近期 infohash，用于主动查询
	channelSize   = 4096

	// BEP 51 采样：并发采样多个节点，而不是单节点定时探测。
	defaultSamplers = 32
	sampleTimeout   = 10 * time.Second
	nodeQueueSize   = 8192
	nodeTrackMax    = 1 << 16 // 记录重采样时间表的地址上限

	// BEP 51 允许节点声明采样集刷新频率；夹取到合理区间，避免异常值
	// 让节点永久不再访问或变成热循环。
	defaultResample = 15 * time.Minute
	minResample     = 1 * time.Minute
	maxResample     = 2 * time.Hour

	// 从路由表补充队列，以及用随机目标 find_node 扩展节点池。
	refillInterval = 5 * time.Second
	walkInterval   = 2 * time.Second
)

// Config 控制爬虫。
type Config struct {
	// Port 是 UDP 监听端口；0 表示随机。
	Port int
	// Enabled=false 完全禁用爬虫（离线环境）。
	Enabled bool
	// Samplers 是并发 BEP 51 采样 worker 数；0 使用默认值。
	Samplers int
	// Logger，nil 使用 log.Default()。
	Logger *log.Logger
}

// Crawler 是运行中（或已禁用）的 DHT 爬虫。
type Crawler struct {
	enabled  bool
	samplers int
	server   *dht.Server
	out      chan string
	cancel   context.CancelFunc
	logger   *log.Logger

	mu    sync.Mutex
	seen  map[[20]byte]struct{}
	ring  [][20]byte // seen 的 FIFO 淘汰顺序
	known [][20]byte // 近期 infohash，用于主动探测

	nodeQ    chan krpc.NodeAddr
	nodeMu   sync.Mutex
	nodeNext map[string]time.Time

	statMu    sync.Mutex
	sampled   int64
	sampleErr int64
	harvested int64
}

// Stats 报告采样活动。Nodes 是路由表大小。
type Stats struct {
	Nodes     int
	Queued    int
	Sampled   int64
	SampleErr int64
	Harvested int64
}

// Start 启动爬虫。Enabled=false 时返回的 Crawler 的 Infohashes 通道为 nil，
// 其余方法仍可安全调用。
func Start(cfg Config) (*Crawler, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = log.Default()
	}
	samplers := cfg.Samplers
	if samplers <= 0 {
		samplers = defaultSamplers
	}
	c := &Crawler{
		enabled:  cfg.Enabled,
		samplers: samplers,
		logger:   logger,
		seen:     make(map[[20]byte]struct{}, seenCapacity),
		nodeQ:    make(chan krpc.NodeAddr, nodeQueueSize),
		nodeNext: make(map[string]time.Time),
	}
	if !cfg.Enabled {
		return c, nil
	}

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: cfg.Port})
	if err != nil {
		return nil, err
	}
	sc := dht.NewDefaultServerConfig()
	sc.Conn = conn
	sc.StartingNodes = func() ([]dht.Addr, error) {
		return dht.ResolveHostPorts(bootstrapNodes)
	}
	sc.OnQuery = c.onQuery
	sc.OnAnnouncePeer = func(infoHash metainfo.Hash, _ net.IP, _ int, _ bool) {
		c.push([20]byte(infoHash))
	}
	s, err := dht.NewServer(sc)
	if err != nil {
		conn.Close()
		return nil, err
	}
	c.server = s
	c.out = make(chan string, channelSize)

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	// 库要求调用方在设置完成后自行启动 TableMaintainer；它会自行 bootstrap。
	go c.server.TableMaintainer()
	go c.refillLoop(ctx)
	go c.walkLoop(ctx)
	for i := 0; i < c.samplers; i++ {
		go c.sampleLoop(ctx)
	}
	logger.Printf("crawler: DHT node listening on %s (%d samplers)",
		conn.LocalAddr(), c.samplers)
	return c, nil
}

// Infohashes 返回新发现 infohash（hex 编码）的通道；禁用时为 nil。
func (c *Crawler) Infohashes() <-chan string { return c.out }

// Enabled 报告爬虫是否在运行。
func (c *Crawler) Enabled() bool { return c.enabled }

// SeenCount 返回当前记住的不重复 infohash 数量。
func (c *Crawler) SeenCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.seen)
}

// Stats 返回采样计数器。禁用的爬虫也可安全调用。
func (c *Crawler) Stats() Stats {
	c.statMu.Lock()
	st := Stats{
		Sampled:   c.sampled,
		SampleErr: c.sampleErr,
		Harvested: c.harvested,
	}
	c.statMu.Unlock()
	if c.server != nil {
		st.Nodes = c.server.NumNodes()
	}
	st.Queued = len(c.nodeQ)
	return st
}

// Close 关闭爬虫。
func (c *Crawler) Close() {
	if c.cancel != nil {
		c.cancel()
	}
	if c.server != nil {
		c.server.Close()
	}
	if c.out != nil {
		close(c.out)
	}
}

// onQuery 观察入站查询。始终返回 true 以让默认处理器回复，保持良好 DHT 公民身份。
func (c *Crawler) onQuery(query *krpc.Msg, _ net.Addr) bool {
	if query.A == nil {
		return true
	}
	switch query.Q {
	case "get_peers":
		c.push(query.A.InfoHash)
	}
	return true
}

// push 记录未见过的 infohash，超出容量时 FIFO 淘汰。
func (c *Crawler) push(ih [20]byte) {
	// 全零 infohash 不是合法种子；anacrolix/torrent 的 AddMagnet 遇到它
	// 会 panic 而不是返回错误，必须在此丢弃。
	if ih == ([20]byte{}) {
		return
	}
	c.mu.Lock()
	if _, ok := c.seen[ih]; ok {
		c.mu.Unlock()
		return
	}
	if len(c.ring) >= seenCapacity {
		delete(c.seen, c.ring[0])
		c.ring = c.ring[1:]
	}
	c.seen[ih] = struct{}{}
	c.ring = append(c.ring, ih)
	if len(c.known) >= knownCapacity {
		c.known = c.known[1:]
	}
	c.known = append(c.known, ih)
	out := c.out
	c.mu.Unlock()

	if out != nil {
		select {
		case out <- hex.EncodeToString(ih[:]):
		default: // 下游繁忙时丢弃，避免阻塞 DHT 处理器
		}
	}
}

func (c *Crawler) refillLoop(ctx context.Context) {
	t := time.NewTicker(refillInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, n := range c.server.Nodes() {
			c.enqueueNode(n.Addr)
		}
	}
}

func (c *Crawler) walkLoop(ctx context.Context) {
	t := time.NewTicker(walkInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		nodes := c.server.Nodes()
		if len(nodes) == 0 {
			continue
		}
		node := nodes[randIntn(len(nodes))]
		res := c.server.FindNode(
			dht.NewAddr(node.Addr.UDP()), int160.FromByteArray(randomID()),
			dht.QueryRateLimiting{},
		)
		c.absorbNodes(res)

		// 顺带对最近见过的 infohash 发 get_peers，让本节点留在其他
		// peer 的路由表中，维持入站查询流量。
		if ih, ok := c.randomKnown(); ok {
			c.server.GetPeers(ctx, dht.NewAddr(node.Addr.UDP()),
				int160.FromByteArray(ih), false, dht.QueryRateLimiting{})
		}
	}
}

func (c *Crawler) sampleLoop(ctx context.Context) {
	for {
		var addr krpc.NodeAddr
		select {
		case <-ctx.Done():
			return
		case addr = <-c.nodeQ:
		}
		c.sampleNode(ctx, addr)
	}
}

func (c *Crawler) sampleNode(ctx context.Context, na krpc.NodeAddr) {
	qctx, cancel := context.WithTimeout(ctx, sampleTimeout)
	defer cancel()

	res := c.server.Query(qctx, dht.NewAddr(na.UDP()), "sample_infohashes", dht.QueryInput{
		MsgArgs:      krpc.MsgArgs{ID: c.server.ID(), Target: randomID()},
		RateLimiting: dht.QueryRateLimiting{},
	})
	c.absorbNodes(res)

	if res.Err != nil || res.Reply.R == nil || res.Reply.R.Samples == nil {
		c.bump(&c.sampleErr)
		return
	}
	samples := *res.Reply.R.Samples
	c.bump(&c.sampled)
	c.addStat(&c.harvested, int64(len(samples)))
	for _, ih := range samples {
		c.push(ih)
	}
	c.scheduleResample(na, res.Reply.R.Interval)
}

func (c *Crawler) scheduleResample(na krpc.NodeAddr, interval *int64) {
	d := defaultResample
	if interval != nil && *interval > 0 {
		d = time.Duration(*interval) * time.Second
	}
	d = min(max(d, minResample), maxResample)
	c.nodeMu.Lock()
	c.nodeNext[na.String()] = time.Now().Add(d)
	c.nodeMu.Unlock()
}

func (c *Crawler) absorbNodes(res dht.QueryResult) {
	if res.Reply.R == nil {
		return
	}
	for _, n := range res.Reply.R.Nodes {
		c.enqueueNode(n.Addr)
	}
	for _, n := range res.Reply.R.Nodes6 {
		c.enqueueNode(n.Addr)
	}
}

func (c *Crawler) enqueueNode(na krpc.NodeAddr) {
	if na.Port == 0 {
		return
	}
	key := na.String()
	now := time.Now()

	c.nodeMu.Lock()
	if next, ok := c.nodeNext[key]; ok && now.Before(next) {
		c.nodeMu.Unlock()
		return
	}
	if len(c.nodeNext) >= nodeTrackMax {
		c.nodeNext = make(map[string]time.Time, nodeTrackMax/2)
	}
	// 先占位让其他 sampler 跳过在途查询；采样成功后会被真实间隔覆盖。
	c.nodeNext[key] = now.Add(minResample)
	c.nodeMu.Unlock()

	select {
	case c.nodeQ <- na:
	default:
	}
}

func randomID() [20]byte {
	var id [20]byte
	rand.Read(id[:])
	return id
}

func (c *Crawler) bump(p *int64) { c.addStat(p, 1) }

func (c *Crawler) addStat(p *int64, n int64) {
	c.statMu.Lock()
	*p += n
	c.statMu.Unlock()
}

func (c *Crawler) randomKnown() ([20]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.known) == 0 {
		return [20]byte{}, false
	}
	return c.known[randIntn(len(c.known))], true
}

func randIntn(n int) int {
	var b [8]byte
	rand.Read(b[:])
	return int(uint64(b[0])|uint64(b[1])<<8|uint64(b[2])<<16|uint64(b[3])<<24) % n
}
