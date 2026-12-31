// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain a copy at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package uidemo 为浏览器（wasm）演示提供一份纯内存的 rpc.Client：
// 假任务数据 + 定时推进的下载进度事件流，不连接任何后端进程。
//
// 它只服务于落地页「在线试用」，不参与真实构建产物的运行时路径。
package uidemo

import (
	"fmt"
	"math/rand"
	"path"
	"strings"
	"sync"
	"time"

	"letgo/internal/api"
	"letgo/internal/rpc"
)

// tickInterval 是模拟进度的心跳间隔。
const tickInterval = 600 * time.Millisecond

// speedState 是演示任务的模拟速率（不属于契约层，只存在 mock 里）。
type speedState struct {
	down float64
	up   float64
}

// mockClient 用内存任务表实现 rpc.Client 的全部方法。
type mockClient struct {
	mu     sync.Mutex
	tasks  map[string]*api.Task
	order  []string
	speeds map[string]*speedState
	seed   api.Settings
	subs   []chan api.Event
	closed bool
	stop   chan struct{}
	once   sync.Once

	hooksMu       sync.Mutex
	onShow        func()
	onShowAddTask func(api.ShowAddTaskParams)
	totalDown     int64
	totalUp       int64
}

func (c *mockClient) speed(id string) *speedState {
	s, ok := c.speeds[id]
	if !ok {
		s = &speedState{down: 1 << 20, up: 64 << 10}
		c.speeds[id] = s
	}
	return s
}

var _ rpc.Client = (*mockClient)(nil)

// New 构造演示客户端并启动进度模拟循环。
func New() rpc.Client {
	c := &mockClient{
		tasks:  map[string]*api.Task{},
		speeds: map[string]*speedState{},
		stop:   make(chan struct{}),
		seed:   defaultSettings(),
	}
	for _, sp := range seedTasks() {
		c.tasks[sp.task.ID] = sp.task
		c.order = append(c.order, sp.task.ID)
		c.speeds[sp.task.ID] = &speedState{down: sp.down, up: sp.up}
	}
	c.recomputeTotals()
	go c.loop()
	return c
}

func (c *mockClient) loop() {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			ticker.Stop()
			return
		case <-ticker.C:
			c.advance()
		}
	}
}

// advance 推进所有 Downloading / Seeding 任务并广播事件。
func (c *mockClient) advance() {
	c.mu.Lock()
	var events []api.Event
	for _, id := range c.order {
		t := c.tasks[id]
		switch t.Status {
		case api.StatusDownloading:
			speed := jitter(c.speed(t.ID).down)
			t.Downloaded += int64(speed * float64(tickInterval/time.Second))
			if t.Downloaded >= t.TotalSize {
				t.Downloaded = t.TotalSize
				if t.Protocol == string(api.ProtoBT) {
					t.Status = api.StatusSeeding
				} else {
					t.Status = api.StatusCompleted
					t.CompletedAt = time.Now()
				}
			}
			c.syncChunks(t)
			t.UpdatedAt = time.Now()
			if t.Downloaded < t.TotalSize {
				remain := t.TotalSize - t.Downloaded
				t.ETASeconds = int64(float64(remain) / maxF(speed, 1))
				t.ETALow = int64(float64(remain) / maxF(speed*1.25, 1))
				t.ETAHigh = int64(float64(remain) / maxF(speed*0.7, 1))
			} else {
				t.ETASeconds, t.ETALow, t.ETAHigh = 0, 0, 0
			}
			events = append(events, api.Event{Why: "progress", Task: copyTask(t), SpeedBPS: speed})
		case api.StatusSeeding:
			up := jitter(c.speed(t.ID).up)
			t.BTUploaded += int64(up * float64(tickInterval/time.Second))
			events = append(events, api.Event{Why: "progress", Task: copyTask(t), SpeedBPS: 0})
		}
	}
	c.recomputeTotals()
	snapshot := c.snapshotLocked()
	c.mu.Unlock()

	for _, ev := range events {
		c.broadcast(ev)
	}
	c.broadcast(api.Event{
		Why:             "speed",
		SpeedBPS:        c.sumSpeed(snapshot),
		UploadBPS:       c.sumUpload(snapshot),
		TotalDownloaded: c.totalDown,
		TotalUploaded:   c.totalUp,
	})
}

func (c *mockClient) sumSpeed(ts []*api.Task) float64 {
	var s float64
	for _, t := range ts {
		if t.Status == api.StatusDownloading {
			s += c.speed(t.ID).down
		}
	}
	return s
}

func (c *mockClient) sumUpload(ts []*api.Task) float64 {
	var s float64
	for _, t := range ts {
		if t.Status == api.StatusSeeding || t.Protocol == string(api.ProtoBT) && t.Status == api.StatusDownloading {
			s += c.speed(t.ID).up
		}
	}
	return s
}

func (c *mockClient) snapshotLocked() []*api.Task {
	out := make([]*api.Task, 0, len(c.order))
	for _, id := range c.order {
		out = append(out, c.tasks[id])
	}
	return out
}

func (c *mockClient) recomputeTotals() {
	var down, up int64
	for _, t := range c.tasks {
		down += t.Downloaded
		up += t.BTUploaded
	}
	c.totalDown, c.totalUp = down, up
}

// syncChunks 按整体完成比例重算各分片进度，保持数组与 ChunkCount 同宽。
func (c *mockClient) syncChunks(t *api.Task) {
	if t.ChunkCount <= 0 || t.TotalSize <= 0 {
		return
	}
	if len(t.ChunkProgress) != t.ChunkCount {
		t.ChunkProgress = make([]int64, t.ChunkCount)
		t.ChunkRanges = make([]int64, t.ChunkCount)
		chunk := t.TotalSize / int64(t.ChunkCount)
		for i := range t.ChunkRanges {
			t.ChunkRanges[i] = chunk
		}
	}
	done := t.Downloaded
	chunk := t.TotalSize / int64(t.ChunkCount)
	for i := range t.ChunkProgress {
		start := int64(i) * chunk
		switch {
		case done >= start+chunk:
			t.ChunkProgress[i] = chunk
		case done <= start:
			t.ChunkProgress[i] = 0
		default:
			t.ChunkProgress[i] = done - start
		}
	}
}

// ---- rpc.Client 实现 ----

func (c *mockClient) List(filter api.StatusFilter, sort api.TaskSort) ([]*api.Task, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*api.Task, 0, len(c.order))
	for _, id := range c.order {
		t := c.tasks[id]
		if matchFilter(t.Status, filter) {
			out = append(out, copyTask(t))
		}
	}
	sortTasks(out, sort)
	return out, nil
}

func matchFilter(s api.Status, f api.StatusFilter) bool {
	switch f {
	case api.FilterAll, "":
		return true
	case api.FilterPending:
		return s == api.StatusPending
	case api.FilterDownloading:
		return s == api.StatusDownloading
	case api.FilterSeeding:
		return s == api.StatusSeeding
	case api.FilterPaused:
		return s == api.StatusPaused
	case api.FilterCompleted:
		return s == api.StatusCompleted
	case api.FilterFailed:
		return s == api.StatusFailed
	case api.FilterFileLost:
		return s == api.StatusFileLost
	}
	return true
}

func sortTasks(ts []*api.Task, sort api.TaskSort) {
	name := func(t *api.Task) string { return fileName(t) }
	switch sort {
	case api.SortCreatedAsc:
	}
	// 演示数据规模很小，直接用选择排序保证语义与稳定即可。
	less := func(a, b *api.Task) bool {
		switch sort {
		case api.SortCreatedAsc:
			return a.CreatedAt.Before(b.CreatedAt)
		case api.SortNameAsc:
			return strings.ToLower(name(a)) < strings.ToLower(name(b))
		case api.SortNameDesc:
			return strings.ToLower(name(a)) > strings.ToLower(name(b))
		case api.SortCompletedDesc:
			return a.CompletedAt.After(b.CompletedAt)
		case api.SortCompletedAsc:
			return a.CompletedAt.Before(b.CompletedAt)
		default:
			return a.CreatedAt.After(b.CreatedAt)
		}
	}
	for i := range ts {
		for j := i + 1; j < len(ts); j++ {
			if less(ts[j], ts[i]) {
				ts[i], ts[j] = ts[j], ts[i]
			}
		}
	}
}

func (c *mockClient) AddTask(in api.AddTaskInput) (*api.Task, error) {
	c.mu.Lock()
	id := fmt.Sprintf("demo-%d", time.Now().UnixNano())
	size := int64(64<<20 + rand.Int63n(1<<30))
	t := &api.Task{
		ID: id, URL: in.URL, SavePath: in.SavePath,
		Protocol: string(in.Protocol), TotalSize: size, SupportRange: true,
		ChunkCount: 8, Status: api.StatusDownloading, Priority: in.Priority,
		Group: in.Group, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	c.speeds[id] = &speedState{down: float64(2<<20) + rand.Float64()*float64(4<<20), up: float64(128 << 10)}
	if in.Protocol == api.ProtoBT || strings.HasPrefix(strings.ToLower(in.URL), "magnet:") {
		t.TotalSize = int64(2<<30 + rand.Int63n(3<<30))
		c.speeds[id].down = 4 << 20
	}
	c.tasks[id] = t
	c.order = append(c.order, id)
	snap := copyTask(t)
	c.mu.Unlock()
	c.broadcast(api.Event{Why: "added", Task: snap})
	return snap, nil
}

func (c *mockClient) Start(taskID string) error {
	return c.setStatus(taskID, func(t *api.Task) {
		t.Status = api.StatusDownloading
		t.ErrorMessage = ""
	})
}

func (c *mockClient) Pause(taskID string) error {
	return c.setStatus(taskID, func(t *api.Task) {
		if t.Status == api.StatusDownloading || t.Status == api.StatusPending {
			t.Status = api.StatusPaused
		} else if t.Status == api.StatusSeeding {
			t.Status = api.StatusCompleted
			t.BTSeedStopped = true
		}
	})
}

func (c *mockClient) ResetTask(taskID string) error {
	return c.setStatus(taskID, func(t *api.Task) {
		t.Downloaded = 0
		t.Status = api.StatusPending
		t.CompletedAt = time.Time{}
		for i := range t.ChunkProgress {
			t.ChunkProgress[i] = 0
		}
	})
}

func (c *mockClient) Delete(taskID string, deleteFiles bool) error {
	c.mu.Lock()
	if _, ok := c.tasks[taskID]; !ok {
		c.mu.Unlock()
		return fmt.Errorf("demo: 任务不存在: %s", taskID)
	}
	ev := api.Event{Why: "deleted", Task: copyTask(c.tasks[taskID])}
	delete(c.tasks, taskID)
	for i, id := range c.order {
		if id == taskID {
			c.order = append(c.order[:i], c.order[i+1:]...)
			break
		}
	}
	c.mu.Unlock()
	c.broadcast(ev)
	return nil
}

func (c *mockClient) SetPriority(taskID string, priority int) error {
	return c.setStatus(taskID, func(t *api.Task) { t.Priority = priority })
}

func (c *mockClient) EditTask(p api.EditTaskParams) error {
	return c.setStatus(p.ID, func(t *api.Task) {
		if p.SavePath != "" {
			t.SavePath = p.SavePath
		}
		if p.ChunkCount > 0 {
			t.ChunkCount = p.ChunkCount
		}
		t.Priority = p.Priority
		t.Group = p.Group
		t.Mirrors = p.Mirrors
		t.ScheduledStartAt = p.ScheduledStartAt
		t.ScheduledStopAt = p.ScheduledStopAt
		t.DownloadLimitKiB = p.DownloadLimitKiB
		t.UploadLimitKiB = p.UploadLimitKiB
	})
}

func (c *mockClient) SetBTFiles(taskID string, files []string) error {
	return c.setStatus(taskID, func(t *api.Task) { t.BTFiles = files })
}

func (c *mockClient) ExportTorrent(taskID string) ([]byte, error) {
	return []byte("d8:announce26:http://demo.tracker/announcet4:name11.demo.torrente"), nil
}

func (c *mockClient) ResumeSeeding(taskID string) error {
	return c.setStatus(taskID, func(t *api.Task) {
		t.Status = api.StatusSeeding
		t.BTForceSeeding = true
		t.BTSeedStopped = false
	})
}

func (c *mockClient) StopSeeding(taskID string) error {
	return c.setStatus(taskID, func(t *api.Task) {
		t.Status = api.StatusCompleted
		t.BTForceSeeding = false
		t.BTSeedStopped = true
	})
}

func (c *mockClient) IsPreparing(taskID string) bool { return false }

func (c *mockClient) setStatus(id string, fn func(*api.Task)) error {
	c.mu.Lock()
	t, ok := c.tasks[id]
	if !ok {
		c.mu.Unlock()
		return fmt.Errorf("demo: 任务不存在: %s", id)
	}
	fn(t)
	t.UpdatedAt = time.Now()
	ev := api.Event{Why: "progress", Task: copyTask(t)}
	c.mu.Unlock()
	c.broadcast(ev)
	return nil
}

func (c *mockClient) Probe(url string) (*api.ProbeResult, error) {
	out := &api.ProbeResult{TotalSize: 128<<20 + rand.Int63n(2<<30), Filename: fileNameFromURL(url)}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(url)), "magnet:") ||
		strings.HasSuffix(strings.ToLower(url), ".torrent") {
		out.Filename = ""
		out.BTName = strings.TrimSuffix(fileNameFromURL(url), ".torrent")
		if out.BTName == "" {
			out.BTName = "demo-seed"
		}
		out.BTFiles = []api.BTFileEntry{
			{Path: "Video/Demo.mkv", Length: out.TotalSize - 4<<20},
			{Path: "Video/Trailer.mp4", Length: 2 << 20},
			{Path: "README.txt", Length: 4 << 10},
		}
	}
	return out, nil
}

func (c *mockClient) SearchTorrents(params api.SearchTorrentsParams) ([]api.TorrentSearchItem, error) {
	return []api.TorrentSearchItem{}, nil
}

func (c *mockClient) SearchPluginsList() ([]api.SearchPlugin, error) {
	return []api.SearchPlugin{}, nil
}

func (c *mockClient) SearchPluginsReload() ([]api.SearchPlugin, error) {
	return []api.SearchPlugin{}, nil
}

func (c *mockClient) SearchPluginSetEnabled(params api.SearchPluginSetEnabledParams) ([]api.SearchPlugin, error) {
	return []api.SearchPlugin{}, nil
}

func (c *mockClient) SearchPluginDelete(file string) ([]api.SearchPlugin, error) {
	return []api.SearchPlugin{}, nil
}

func (c *mockClient) SearchPluginImportZip(data []byte) (api.SearchPluginImportZipResult, error) {
	return api.SearchPluginImportZipResult{Imported: []string{}, Plugins: []api.SearchPlugin{}}, nil
}

func (c *mockClient) BTTaskDetail(taskID string) (*api.BTDetail, error) {
	c.mu.Lock()
	t, ok := c.tasks[taskID]
	c.mu.Unlock()
	if !ok || t.Protocol != string(api.ProtoBT) {
		return nil, fmt.Errorf("demo: 不是 BT 任务: %s", taskID)
	}
	sp := c.speed(taskID)
	pieces := 512
	done := pieces * int(t.Downloaded) / max(int(t.TotalSize), 1)
	buckets := make([]uint8, 128)
	complete := make([]uint8, 128)
	for i := range buckets {
		filled := float64(done) / float64(pieces)
		if rand.Float64() < filled {
			buckets[i] = uint8(40 + rand.Intn(216))
			if rand.Float64() < filled*1.1 {
				complete[i] = buckets[i]
			}
		}
	}
	d := &api.BTDetail{
		Name: fileName(t), InfoHash: fmt.Sprintf("%040x", rand.Int63()),
		Total: t.TotalSize, Downloaded: t.Downloaded, Uploaded: t.BTUploaded,
		SpeedBPS: sp.down, UploadBPS: sp.up,
		Peers: 12 + rand.Intn(20), TotalPeers: 60, Seeders: 34, Leechers: 12,
		PieceLength: 256 << 10, Pieces: pieces, PiecesDone: done,
		PieceBuckets: buckets, CompletePieceBuckets: complete,
		Seeding:  t.Status == api.StatusSeeding,
		Complete: t.Downloaded >= t.TotalSize,
		Files: []api.FileProgress{
			{Path: "Video/Demo.mkv", Length: t.TotalSize - 4<<20, Completed: t.Downloaded - (2 << 20)},
			{Path: "Video/Trailer.mp4", Length: 2 << 20, Completed: 2 << 20},
			{Path: "README.txt", Length: 4 << 10, Completed: 4 << 10},
		},
		Trackers: []string{"https://tracker.demo.example/announce", "udp://tracker.example.org:1337/announce"},
		TrackerStatuses: []api.TrackerStatus{
			{URL: "https://tracker.demo.example/announce", Status: "ok", Successes: 14, Failures: 0},
			{URL: "udp://tracker.example.org:1337/announce", Status: "ok", Successes: 9, Failures: 1},
		},
		State: api.BTStateDownloading,
	}
	if d.Complete {
		d.State = api.BTStateSeeding
	}
	for i := 0; i < 8; i++ {
		d.PeerList = append(d.PeerList, api.PeerInfo{
			Addr:   fmt.Sprintf("203.0.113.%d:%d", 10+i, 40000+rand.Intn(20000)),
			Source: "pex", Network: "utp", DownBPS: rand.Float64() * float64(800<<10),
			UpBPS: rand.Float64() * float64(40<<10), Downloaded: rand.Int63n(64 << 20),
			Uploaded: rand.Int63n(8 << 20), Pieces: rand.Intn(200),
		})
	}
	return d, nil
}

func (c *mockClient) Settings() api.Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seed
}

func (c *mockClient) GetSettings() (api.Settings, error) { return c.Settings(), nil }

func (c *mockClient) SaveSettings(s api.Settings) error {
	c.mu.Lock()
	c.seed = s
	c.mu.Unlock()
	return nil
}

func (c *mockClient) ResetSettings() (api.Settings, error) {
	d := defaultSettings()
	c.mu.Lock()
	c.seed = d
	c.mu.Unlock()
	return d, nil
}

func (c *mockClient) ResetSourceProfiles() error { return nil }

func (c *mockClient) RemoteBuiltinGet() (api.RemoteBuiltinConfig, error) {
	return api.RemoteBuiltinConfig{Username: "demo"}, nil
}

func (c *mockClient) RemoteBuiltinConfigure(api.RemoteBuiltinConfig) error { return nil }

func (c *mockClient) OAuthBindingList() (api.OAuthBindingList, error) {
	return api.OAuthBindingList{}, nil
}

func (c *mockClient) OAuthBindingDelete(api.OAuthBindingDelete) error { return nil }

func (c *mockClient) Subscribe() (<-chan api.Event, func()) {
	ch := make(chan api.Event, 64)
	c.mu.Lock()
	c.subs = append(c.subs, ch)
	c.mu.Unlock()
	return ch, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		for i, s := range c.subs {
			if s == ch {
				c.subs = append(c.subs[:i], c.subs[i+1:]...)
				close(ch)
				return
			}
		}
	}
}

func (c *mockClient) SetOnShow(f func()) {
	c.hooksMu.Lock()
	c.onShow = f
	c.hooksMu.Unlock()
}

func (c *mockClient) SetOnShowAddTask(f func(api.ShowAddTaskParams)) {
	c.hooksMu.Lock()
	c.onShowAddTask = f
	c.hooksMu.Unlock()
}

func (c *mockClient) SetOnShowSettings(f func()) {}
func (c *mockClient) SetOnLanguage(f func())     {}
func (c *mockClient) SetOnClose(f func())        {}

func (c *mockClient) broadcast(ev api.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, ch := range c.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (c *mockClient) Close() error {
	c.once.Do(func() { close(c.stop) })
	return nil
}

// ---- 辅助 ----

// copyTask 复制任务并克隆切片字段：事件消费者拿到的快照不会与后续
// 模拟推进共享底层数组。
func copyTask(t *api.Task) *api.Task {
	cp := *t
	if t.ChunkProgress != nil {
		cp.ChunkProgress = append([]int64(nil), t.ChunkProgress...)
	}
	if t.ChunkRanges != nil {
		cp.ChunkRanges = append([]int64(nil), t.ChunkRanges...)
	}
	if t.Mirrors != nil {
		cp.Mirrors = append([]string(nil), t.Mirrors...)
	}
	if t.BTFiles != nil {
		cp.BTFiles = append([]string(nil), t.BTFiles...)
	}
	return &cp
}

func fileName(t *api.Task) string {
	if n := fileNameFromURL(t.URL); n != "" {
		return n
	}
	return path.Base(t.SavePath)
}

func fileNameFromURL(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	return path.Base(strings.TrimRight(raw, "/"))
}

func jitter(base float64) float64 {
	if base <= 0 {
		return 0
	}
	return base * (0.7 + rand.Float64()*0.6)
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
