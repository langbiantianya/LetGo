// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package settings

import (
	"path/filepath"
	"testing"

	"letgo/internal/store"
)

func TestBTMaxConnsDefaultsNormalizeAndUpgrade(t *testing.T) {
	def := Defaults()
	if def.BTMaxDownloadConns != store.DefaultBTMaxDownloadConns || def.BTMaxUploadConns != store.DefaultBTMaxUploadConns {
		t.Fatalf("Defaults BT max conns = %d/%d, want %d/%d",
			def.BTMaxDownloadConns, def.BTMaxUploadConns,
			store.DefaultBTMaxDownloadConns, store.DefaultBTMaxUploadConns)
	}

	n := Normalize(store.Settings{BTMaxPeers: 90, BTMaxDownloadConns: 0, BTMaxUploadConns: 5000})
	if n.BTMaxDownloadConns != 90 || n.BTMaxUploadConns != store.MaxBTMaxConns {
		t.Errorf("Normalize BT max conns = %d/%d, want 90/%d",
			n.BTMaxDownloadConns, n.BTMaxUploadConns, store.MaxBTMaxConns)
	}

	// 模拟老库升级：只有旧字段 BTMaxPeers=70，新列保持 DB 默认 0。
	// Load 应把两项都物化为 70，避免升级后用户的自定义值静默丢失。
	oldPicker := pickBTPort
	pickBTPort = func() int { return 51413 }
	defer func() { pickBTPort = oldPicker }()

	st, err := store.Open(filepath.Join(t.TempDir(), "upgrade.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	if err := st.SaveSettings(store.Settings{
		DefaultSaveDir: t.TempDir(),
		BTMaxPeers:     70,
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	got, err := Load(st, false)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.BTMaxDownloadConns != 70 || got.BTMaxUploadConns != 70 {
		t.Errorf("upgraded BT max conns = %d/%d, want 70/70 (inherited from BTMaxPeers)",
			got.BTMaxDownloadConns, got.BTMaxUploadConns)
	}
}
