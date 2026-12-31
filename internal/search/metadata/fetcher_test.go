// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package metadata

import (
	"testing"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

func TestValidInfohash(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"typical", "97a29535b9e2f0e46a1b09a4b0c0e4f0a1b2c3d4", true},
		{"uppercase", "97A29535B9E2F0E46A1B09A4B0C0E4F0A1B2C3D4", true},
		{"all zeros", "0000000000000000000000000000000000000000", false},
		{"empty", "", false},
		{"too short", "97a29535", false},
		{"too long", "97a29535b9e2f0e46a1b09a4b0c0e4f0a1b2c3d4f", false},
		{"non-hex", "97a29535b9e2f0e46a1b09a4b0c0e4f0a1b2c3zz", false},
		{"leading zeros are fine", "0000000000000000000000000000000000000001", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := validInfohash(tc.in); got != tc.want {
				t.Fatalf("validInfohash(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestMetadataStorageRejectsPayload(t *testing.T) {
	st, err := (metadataStorage{}).OpenTorrent(t.Context(), &metainfo.Info{}, metainfo.Hash{})
	if err != nil {
		t.Fatal(err)
	}
	piece := st.Piece(metainfo.Piece{})
	if n, err := piece.WriteAt([]byte("payload"), 0); n != 0 || err == nil {
		t.Fatal("payload write accepted")
	}
	if n, err := piece.ReadAt(make([]byte, 1), 0); n != 0 || err == nil {
		t.Fatal("payload read accepted")
	}
	if c := piece.Completion(); !c.Ok || c.Complete {
		t.Fatalf("completion = %+v", c)
	}
}

func TestMetadataClientConfigDisablesPayload(t *testing.T) {
	cfg := metadataClientConfig()
	if !cfg.NoUpload || cfg.Seed || !cfg.NoDefaultPortForwarding {
		t.Fatalf("unsafe metadata client config: NoUpload=%v Seed=%v NoDefaultPortForwarding=%v",
			cfg.NoUpload, cfg.Seed, cfg.NoDefaultPortForwarding)
	}
	if cfg.Callbacks.ReadMessage == nil {
		t.Fatal("ReadMessage callback must be installed")
	}
}

func TestParseTorrent(t *testing.T) {
	info := metainfo.Info{
		Name:        "single.bin",
		Length:      4,
		PieceLength: 4,
		Pieces:      make([]byte, 20),
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	mi := &metainfo.MetaInfo{InfoBytes: infoBytes}
	data, err := bencode.Marshal(mi)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := ParseTorrent(data, 50)
	if err != nil {
		t.Fatalf("ParseTorrent: %v", err)
	}
	wantHash := mi.HashInfoBytes().HexString()
	if rec.InfoHash != wantHash || rec.Name != "single.bin" || rec.TotalSize != 4 || rec.FileCount != 1 {
		t.Fatalf("parsed single-file metadata mismatch: %+v want hash=%s", rec, wantHash)
	}
	if len(rec.Files) != 1 || rec.Files[0].Path != "single.bin" || rec.Files[0].Size != 4 {
		t.Fatalf("parsed files mismatch: %+v", rec.Files)
	}

	multi := metainfo.Info{
		Name:        "pack",
		PieceLength: 8,
		Pieces:      make([]byte, 20),
		Files: []metainfo.FileInfo{
			{Path: []string{"alpha.txt"}, Length: 3},
			{Path: []string{"sub", "beta.txt"}, Length: 5},
		},
	}
	multiInfo, err := bencode.Marshal(multi)
	if err != nil {
		t.Fatal(err)
	}
	multiData, err := bencode.Marshal(&metainfo.MetaInfo{InfoBytes: multiInfo})
	if err != nil {
		t.Fatal(err)
	}
	rec, err = ParseTorrent(multiData, 1)
	if err != nil {
		t.Fatalf("ParseTorrent multi: %v", err)
	}
	if rec.Name != "pack" || rec.TotalSize != 8 || rec.FileCount != 2 || len(rec.Files) != 1 ||
		rec.Files[0].Path != "alpha.txt" || rec.Files[0].Size != 3 {
		t.Fatalf("parsed multi-file metadata mismatch: %+v", rec)
	}

	if _, err := ParseTorrent(nil, 50); err == nil {
		t.Fatal("empty torrent data should fail")
	}
	if _, err := ParseTorrent([]byte("not a torrent"), 50); err == nil {
		t.Fatal("invalid torrent data should fail")
	}
}
