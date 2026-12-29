// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package bittorrent

import (
	"context"
	"testing"
)

func TestDesiredMaxConnsAndFallback(t *testing.T) {
	cases := []struct {
		name       string
		cfg        Config
		downloadOk int
		uploadOk   int
	}{
		{
			name:       "zero config falls back to default 50",
			cfg:        Config{},
			downloadOk: 50,
			uploadOk:   50,
		},
		{
			name:       "legacy MaxPeersPerTorrent is fallback for both",
			cfg:        Config{MaxPeersPerTorrent: 80},
			downloadOk: 80,
			uploadOk:   80,
		},
		{
			name: "explicit directional limits win over legacy MaxPeersPerTorrent",
			cfg: Config{
				MaxPeersPerTorrent:         80,
				MaxDownloadConnsPerTorrent: 30,
				MaxUploadConnsPerTorrent:   150,
			},
			downloadOk: 30,
			uploadOk:   150,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := desiredMaxConns(tc.cfg, false); got != tc.downloadOk {
				t.Errorf("download max conns = %d, want %d", got, tc.downloadOk)
			}
			if got := desiredMaxConns(tc.cfg, true); got != tc.uploadOk {
				t.Errorf("upload max conns = %d, want %d", got, tc.uploadOk)
			}
		})
	}
}

func TestRequiresRestartIgnoresDirectionalMaxConns(t *testing.T) {
	base := Config{
		ListenPort:                 51413,
		MaxPeersPerTorrent:         50,
		MaxDownloadConnsPerTorrent: 50,
		MaxUploadConnsPerTorrent:   50,
	}
	next := base
	next.MaxDownloadConnsPerTorrent = 25
	next.MaxUploadConnsPerTorrent = 200
	if requiresRestart(base, next) {
		t.Error("changing download/upload max conns must not require client restart")
	}
}

func TestHandleMaxConnsApplyLiveWithoutClientRestart(t *testing.T) {
	requireLoopback(t)
	_, torrentBytes := makeSingleFileTorrent(t, "conn-limit.bin", fakePayload(64*1024), 16*1024)

	m, err := New(Config{
		ListenPort:                 0,
		EnableDHT:                  false,
		EnablePEX:                  false,
		MaxDownloadConnsPerTorrent: 12,
		MaxUploadConnsPerTorrent:   80,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer m.Close()

	h, err := m.AddTorrentBytes(context.Background(), torrentBytes, t.TempDir())
	if err != nil {
		t.Fatalf("AddTorrentBytes: %v", err)
	}
	defer h.Close()

	clPtr := m.cl
	getApplied := func() int {
		h.connsMu.Lock()
		defer h.connsMu.Unlock()
		return h.appliedMaxConns
	}
	if got := getApplied(); got != 12 {
		t.Fatalf("initial applied max conns = %d, want 12 (download limit)", got)
	}

	// 调高下载上限、调低上传上限：必须原地生效且重建标记保持 false。
	m.ApplyConfig(Config{
		ListenPort:                 m.cfg.ListenPort,
		EnableDHT:                  false,
		EnablePEX:                  false,
		MaxDownloadConnsPerTorrent: 24,
		MaxUploadConnsPerTorrent:   60,
	})
	m.mu.Lock()
	clSame := m.cl == clPtr
	restartPending := m.restartPending
	m.mu.Unlock()
	if !clSame || restartPending {
		t.Fatalf("ApplyConfig restarted or scheduled restart (clSame=%v restartPending=%v), want live update", clSame, restartPending)
	}
	if got := getApplied(); got != 24 {
		t.Errorf("after ApplyConfig applied max conns = %d, want 24", got)
	}

	// 切换到做种/上传角色后应使用上传上限，切回未完成则回到下载上限。
	h.applyMaxConnsForComplete(true)
	if got := getApplied(); got != 60 {
		t.Errorf("complete role applied max conns = %d, want 60", got)
	}
	h.applyMaxConnsForComplete(false)
	if got := getApplied(); got != 24 {
		t.Errorf("incomplete role applied max conns = %d, want 24", got)
	}
}
