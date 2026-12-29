// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package urllauncher

import (
	"testing"
	"time"
)

func TestHandleURL(t *testing.T) {
	rawURL := "letgo://download?url=https%3A%2F%2Fexample.com%2Ffile.zip&name=file.zip&ua=Mozilla%2F5.0"
	req, err := HandleURL(rawURL)
	if err != nil {
		t.Fatalf("HandleURL failed: %v", err)
	}
	if req.URL != "https://example.com/file.zip" {
		t.Errorf("URL = %q, want %q", req.URL, "https://example.com/file.zip")
	}
	if req.Name != "file.zip" {
		t.Errorf("Name = %q, want %q", req.Name, "file.zip")
	}
	if req.UA != "Mozilla/5.0" {
		t.Errorf("UA = %q, want %q", req.UA, "Mozilla/5.0")
	}
}

func TestHandleURLAcceptsLegacyScheme(t *testing.T) {
	req, err := HandleURL("lgom://download?url=https%3A%2F%2Fexample.com%2Flegacy.zip")
	if err != nil {
		t.Fatalf("HandleURL legacy lgom:// failed: %v", err)
	}
	if req.URL != "https://example.com/legacy.zip" {
		t.Fatalf("URL = %q", req.URL)
	}
}

func TestHandleURLInvalid(t *testing.T) {
	_, err := HandleURL("http://example.com")
	if err == nil {
		t.Error("Expected error for invalid scheme")
	}
}

func TestSendEnsureEngineForwardsToPrimary(t *testing.T) {
	SetBaseDir(t.TempDir())
	got := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- ListenAndServeControl(func(string) {}, func() { got <- struct{}{} })
	}()

	deadline := time.Now().Add(3 * time.Second)
	for {
		err := SendEnsureEngine()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("SendEnsureEngine: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case <-got:
	case err := <-done:
		t.Fatalf("ListenAndServeControl returned early: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for ensure-engine request")
	}
}
