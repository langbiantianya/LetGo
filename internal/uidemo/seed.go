// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain a copy at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package uidemo

import (
	"time"

	"letgo/internal/api"
)

// downloadDir 是演示任务的保存目录（纯展示，不触碰文件系统）。
const downloadDir = "/home/letgo/Downloads"

// defaultSettings 返回一份贴近默认值的设置快照，供演示的设置页渲染。
func defaultSettings() api.Settings {
	return api.Settings{
		DefaultSaveDir:         downloadDir,
		DefaultThreads:         8,
		MinChunkSize:           8 << 20,
		UserAgent:              "Mozilla/5.0 (X11; Linux x86_64) LetGo/0.1",
		FTPPassive:             true,
		TaskSort:               api.SortCreatedDesc,
		ProxyMode:              api.ProxyModeSystem,
		LimitEnabled:           true,
		DownloadLimitKiB:       0,
		UploadLimitKiB:         0,
		MaxConcurrent:          3,
		MaxRetries:             5,
		StallTimeoutSec:        120,
		AutoStart:              true,
		ResumeOnStartup:        true,
		ConfirmBeforeExit:      true,
		DesktopNotifications:   true,
		ClipboardWatch:         true,
		LogLevel:               "info",
		RpcTransport:           "grpc",
		BTPort:                 54213,
		BTMaxPeers:             60,
		BTMaxDownloadConns:     55,
		BTMaxUploadConns:       25,
		BTDHT:                  true,
		BTPEX:                  true,
		BTSeedRatio:            1.0,
		BTMaxSeeding:           5,
		BTMaxUploading:         4,
		BTSeedRotateMin:        30,
		BTMaxConcurrent:        5,
		BTEncryption:           "preferred",
		BTHTTPTracker:          true,
		BTUDPTracker:           true,
		BTIPv6Mode:             "auto",
		BTLocalDiscovery:       true,
		BTUTP:                  true,
		BTUPnP:                 true,
		BTMaxUnverifiedMiB:     64,
		BTMaxPeerReqKiB:        1024,
		BTPeersHighWater:       200,
		AdaptiveEnabled:        true,
		AdaptiveConcurrency:    true,
		AdaptiveRetry:          true,
		MultiSource:            true,
		BandwidthBroker:        true,
		AdaptiveMinConcurrency: 1,
		AdaptiveMaxConcurrency: 32,
		BandwidthBTDownloadWeight: 3,
		BandwidthBTUploadWeight:   1,
		RemoteEnabled:          false,
		RemoteMode:             api.RemoteModeAPI,
		RemoteHost:             api.DefaultRemoteHost,
		RemotePort:             api.DefaultRemotePort,
	}
}

// seedSpec 把一个演示任务与它的模拟速率绑在一起。
type seedSpec struct {
	task *api.Task
	down float64
	up   float64
}

// seedTasks 构造覆盖全部状态枚举的演示任务集。
func seedTasks() []seedSpec {
	now := time.Now()
	mk := func(id, url string, size, done int64, status api.Status, created time.Time) *api.Task {
		return &api.Task{
			ID: id, URL: url, SavePath: downloadDir,
			Protocol: string(api.ProtoHTTPS), TotalSize: size, Downloaded: done,
			SupportRange: true, ChunkCount: 8, MinChunkSize: 8 << 20,
			Status: status, CreatedAt: created, UpdatedAt: now,
			CompletedAt:  created.Add(20 * time.Minute),
			IsAllocated:  true,
			DigestAlgorithm: "sha256",
			Priority:     0,
		}
	}

	iso := mk("demo-ubuntu-iso", "https://releases.example.org/ubuntu/24.04.3/ubuntu-24.04.3-desktop-amd64.iso",
		4_831_838_208, 2_278_245_120, api.StatusDownloading, now.Add(-42*time.Minute))
	iso.Mirrors = []string{"https://mirror2.example.org/ubuntu-24.04.3-desktop-amd64.iso"}

	tor := mk("demo-distro-torrent", "magnet:?xt=urn:btih:c12fe1c06bba254a9dc9f519b335aa7c1367a88a&dn=LinuxFromScratch-12.3",
		1_342_177_280, 1_342_177_280, api.StatusSeeding, now.Add(-26*time.Hour))
	tor.Protocol = string(api.ProtoBT)
	tor.BTUploaded = 612_000_000
	tor.BTFiles = []string{"LinuxFromScratch-12.3", "LinuxFromScratch-12.3/README"}
	tor.BTSequential = true
	tor.Group = "Linux 发行版"

	pause := mk("demo-game-pack", "https://cdn.example.net/packs/texture-pack-v9.zip",
		734_003_200, 214_958_080, api.StatusPaused, now.Add(-3*time.Hour))

	done1 := mk("demo-node-lts", "https://nodejs.org/dist/v22.14.0/node-v22.14.0-linux-x64.tar.xz",
		29_783_040, 29_783_040, api.StatusCompleted, now.Add(-50*time.Hour))
	done1.Protocol = string(api.ProtoHTTP)

	done2 := mk("demo-docs-pdf", "https://example.org/docs/handbook-2026.pdf",
		15_837_088, 15_837_088, api.StatusCompleted, now.Add(-55*time.Hour))
	done2.Group = "文档"

	pending := mk("demo-kernel-src", "https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-6.18.3.tar.xz",
		150_994_944, 0, api.StatusPending, now.Add(-8*time.Minute))
	pending.Priority = 1

	failed := mk("demo-private-archive", "https://files.example.io/team/archive-2025.tar.gz",
		1_073_741_824, 88_080_128, api.StatusFailed, now.Add(-80*time.Hour))
	failed.ErrorMessage = "HTTP 403 Forbidden：需要登录凭据"
	failed.ErrorKind = "http-status"

	lost := mk("demo-demo-build", "https://artifacts.example.org/builds/app-1.4.2.AppImage",
		121_634_816, 121_634_816, api.StatusFileLost, now.Add(-96*time.Hour))

	seedChunkLayout([]*api.Task{iso, tor, pause, done1, done2, pending, failed, lost})

	return []seedSpec{
		{iso, 6 << 20, 0},
		{tor, 0, 420 << 10},
		{pause, 3 << 20, 0},
		{done1, 0, 0},
		{done2, 0, 0},
		{pending, 0, 0},
		{failed, 0, 0},
		{lost, 0, 0},
	}
}

// seedChunkLayout 按最终进度初始化分片数组，让首帧就能看到分片视图。
func seedChunkLayout(tasks []*api.Task) {
	for _, t := range tasks {
		if t.TotalSize <= 0 || t.ChunkCount <= 0 {
			continue
		}
		before := t.Downloaded
		t.Downloaded = 0
		// 借用 advance 的同一套分片算法，逐帧推进到目标进度。
		t.Downloaded = before
		chunk := t.TotalSize / int64(t.ChunkCount)
		t.ChunkProgress = make([]int64, t.ChunkCount)
		t.ChunkRanges = make([]int64, t.ChunkCount)
		for i := range t.ChunkRanges {
			t.ChunkRanges[i] = chunk
		}
		done := t.Downloaded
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
}
