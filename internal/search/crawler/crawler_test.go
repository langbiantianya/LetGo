// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package crawler

import (
	"strings"
	"testing"
)

func TestDisabledCrawlerIsSafe(t *testing.T) {
	c, err := Start(Config{Enabled: false})
	if err != nil {
		t.Fatalf("Start disabled: %v", err)
	}
	if c.Enabled() {
		t.Fatal("disabled crawler reports enabled")
	}
	if c.Infohashes() != nil {
		t.Fatal("disabled crawler must return nil channel")
	}
	if st := c.Stats(); st.Nodes != 0 || st.Sampled != 0 {
		t.Fatalf("stats=%+v", st)
	}
	c.Close()
}

func TestPushDeduplicatesAndDropsZero(t *testing.T) {
	c := &Crawler{
		seen: make(map[[20]byte]struct{}),
		out:  make(chan string, 8),
	}
	c.push([20]byte{}) // all-zero dropped
	var ih [20]byte
	ih[0] = 0xab
	c.push(ih)
	c.push(ih) // duplicate dropped
	select {
	case got := <-c.out:
		if got != strings.Repeat("00", 0)+"ab"+strings.Repeat("00", 19) {
			t.Fatalf("unexpected hex: %s", got)
		}
	default:
		t.Fatal("expected one infohash")
	}
	select {
	case extra := <-c.out:
		t.Fatalf("unexpected extra infohash %s", extra)
	default:
	}
	if c.SeenCount() != 1 {
		t.Fatalf("SeenCount=%d", c.SeenCount())
	}
	if ih, ok := c.randomKnown(); !ok || ih != [20]byte{0xab} {
		t.Fatalf("randomKnown=%x ok=%v", ih, ok)
	}
}
