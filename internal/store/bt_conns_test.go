// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package store

import (
	"path/filepath"
	"testing"
)

func TestBTMaxConnsDefaultsFallbackAndRoundTrip(t *testing.T) {
	var zero Settings
	if got := zero.EffectiveBTMaxDownloadConns(); got != DefaultBTMaxDownloadConns {
		t.Errorf("zero EffectiveBTMaxDownloadConns = %d, want %d", got, DefaultBTMaxDownloadConns)
	}
	if got := zero.EffectiveBTMaxUploadConns(); got != DefaultBTMaxUploadConns {
		t.Errorf("zero EffectiveBTMaxUploadConns = %d, want %d", got, DefaultBTMaxUploadConns)
	}

	legacy := Settings{BTMaxPeers: 120}
	if got := legacy.EffectiveBTMaxDownloadConns(); got != 120 {
		t.Errorf("legacy BTMaxPeers=120 fallback download = %d, want 120", got)
	}
	if got := legacy.EffectiveBTMaxUploadConns(); got != 120 {
		t.Errorf("legacy BTMaxPeers=120 fallback upload = %d, want 120", got)
	}

	clamped := Settings{BTMaxDownloadConns: 5000, BTMaxUploadConns: -3, BTMaxPeers: 80}
	if got := clamped.EffectiveBTMaxDownloadConns(); got != MaxBTMaxConns {
		t.Errorf("clamped download = %d, want %d", got, MaxBTMaxConns)
	}
	if got := clamped.EffectiveBTMaxUploadConns(); got != 80 {
		t.Errorf("negative upload should fall back to BTMaxPeers=80, got %d", got)
	}

	st, err := Open(filepath.Join(t.TempDir(), "bt_conns.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	s := Settings{
		DefaultSaveDir:     t.TempDir(),
		BTMaxPeers:         80,
		BTMaxDownloadConns: 35,
		BTMaxUploadConns:   200,
	}
	if err := st.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	got, err := st.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if got.BTMaxDownloadConns != 35 || got.BTMaxUploadConns != 200 {
		t.Errorf("persisted BT max conns = %d/%d, want 35/200", got.BTMaxDownloadConns, got.BTMaxUploadConns)
	}
}
