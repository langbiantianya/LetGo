// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package enginesync

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"

	"letgo/internal/api"
	"letgo/internal/engineinfo"
)

func makeTorrentBytes(t *testing.T, name string, length int64) []byte {
	t.Helper()
	infoBytes, err := bencode.Marshal(metainfo.Info{
		Name:        name,
		Length:      length,
		PieceLength: length,
		Pieces:      make([]byte, 20),
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := bencode.Marshal(&metainfo.MetaInfo{InfoBytes: infoBytes})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type fakeEngine struct {
	t          *testing.T
	token      string
	srv        *httptest.Server
	mu         sync.Mutex
	tasks      []api.Task
	export     map[string][]byte
	exports    map[string]int
	listCalls  int
	lastFilter string
	lastSort   string
}

func newFakeEngine(t *testing.T, token string, tasks []api.Task, exports map[string][]byte) *fakeEngine {
	t.Helper()
	fe := &fakeEngine{
		t:       t,
		token:   token,
		tasks:   append([]api.Task(nil), tasks...),
		export:  exports,
		exports: map[string]int{},
	}
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fe.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+fe.token {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		switch r.URL.Path {
		case engineRPCPrefix + methodList:
			var req listRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
				return
			}
			fe.mu.Lock()
			fe.listCalls++
			fe.lastFilter = req.Filter
			fe.lastSort = req.Sort
			tasks := append([]api.Task(nil), fe.tasks...)
			fe.mu.Unlock()
			out := api.ListResult{Tasks: make([]*api.Task, 0, len(tasks))}
			for i := range tasks {
				task := tasks[i]
				out.Tasks = append(out.Tasks, &task)
			}
			writeJSON(w, http.StatusOK, out)
		case engineRPCPrefix + methodExportTorrent:
			var req exportTorrentRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
				return
			}
			fe.mu.Lock()
			fe.exports[req.ID]++
			data, ok := fe.export[req.ID]
			fe.mu.Unlock()
			if !ok {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "metadata is not available yet"})
				return
			}
			writeJSON(w, http.StatusOK, api.ExportTorrentResult{Data: data})
		default:
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		}
	}))
	t.Cleanup(fe.srv.Close)
	return fe
}

func (f *fakeEngine) setTasks(tasks []api.Task) {
	f.mu.Lock()
	f.tasks = append([]api.Task(nil), tasks...)
	f.mu.Unlock()
}

func (f *fakeEngine) exportCalls(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.exports[id]
}

func (f *fakeEngine) exportCounts() map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]int, len(f.exports))
	for k, v := range f.exports {
		out[k] = v
	}
	return out
}

func (f *fakeEngine) listQuery() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastFilter, f.lastSort
}

func writeEngineDiscovery(t *testing.T, dir string, srv *httptest.Server, token, transport string) {
	t.Helper()
	addr := "tcp:" + strings.TrimPrefix(srv.URL, "http://")
	if err := engineinfo.Write(dir, engineinfo.Info{
		Version:   engineinfo.Version,
		Addr:      addr,
		Token:     token,
		Transport: transport,
		PID:       1,
		ConfigDir: dir,
	}); err != nil {
		t.Fatalf("engineinfo.Write: %v", err)
	}
}

func TestSyncExportsBTTasksOnceAndPrunesDeletedTasks(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tasks := []api.Task{
		{ID: "a", URL: "magnet:?xt=urn:btih:old", Protocol: "BT", CreatedAt: base},
		{ID: "b", URL: "magnet:?xt=urn:btih:legacy", Protocol: "", CreatedAt: base.Add(time.Minute)},
		{ID: "pending", URL: "magnet:?xt=urn:btih:pending", Protocol: "BT", CreatedAt: base.Add(2 * time.Minute)},
		{ID: "http", URL: "https://example.test/file.zip", Protocol: "HTTP", CreatedAt: base},
	}
	exports := map[string][]byte{
		"a": makeTorrentBytes(t, "alpha.bin", 4),
		"b": makeTorrentBytes(t, "beta.bin", 8),
	}
	fe := newFakeEngine(t, "tok", tasks, exports)
	writeEngineDiscovery(t, dir, fe.srv, "tok", "http")

	s := New(Config{ConfigDir: dir, MaxFiles: 10})
	res, err := s.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if res.Tasks != 3 || res.Exported != 2 || res.Skipped != 1 || len(res.Items) != 2 {
		t.Fatalf("first sync result mismatch: %+v", res)
	}
	byName := map[string]Item{}
	for _, it := range res.Items {
		byName[it.Record.Name] = it
	}
	alpha, ok := byName["alpha.bin"]
	if !ok || alpha.Record.TotalSize != 4 || alpha.Record.FileCount != 1 || !alpha.CreatedAt.Equal(base) {
		t.Fatalf("alpha item mismatch: %+v", alpha)
	}
	beta, ok := byName["beta.bin"]
	if !ok || beta.Record.TotalSize != 8 || !beta.CreatedAt.Equal(base.Add(time.Minute)) {
		t.Fatalf("beta item mismatch: %+v", beta)
	}
	calls := fe.exportCounts()
	if calls["http"] != 0 {
		t.Fatalf("non-BT task should not be exported: %d", calls["http"])
	}
	if calls["a"] != 1 || calls["b"] != 1 || calls["pending"] != 1 {
		t.Fatalf("unexpected export calls: %+v", calls)
	}
	if filter, sort := fe.listQuery(); filter != "all" || sort != "created_desc" {
		t.Fatalf("list request filter/sort = %q/%q", filter, sort)
	}

	res, err = s.Sync(context.Background())
	if err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	if res.Tasks != 3 || res.Exported != 0 || res.Skipped != 1 || len(res.Items) != 0 {
		t.Fatalf("second sync should skip cached tasks and retry pending: %+v", res)
	}
	calls = fe.exportCounts()
	if calls["a"] != 1 || calls["b"] != 1 || calls["pending"] != 2 {
		t.Fatalf("unexpected export calls after second sync: %+v", calls)
	}
	st := s.Stats()
	if st.Tasks != 3 || st.Runs != 2 || st.Errors != 0 || st.Exported != 2 || st.Skipped != 2 ||
		st.LastSuccess == 0 || st.LastError != "" {
		t.Fatalf("stats mismatch: %+v", st)
	}

	// 删除任务后缓存被清理；重新加入同一任务 ID 会重新导出。
	fe.setTasks([]api.Task{
		{ID: "b", URL: "magnet:?xt=urn:btih:legacy", Protocol: "", CreatedAt: base.Add(time.Minute)},
		{ID: "http", URL: "https://example.test/file.zip", Protocol: "HTTP", CreatedAt: base},
	})
	res, err = s.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync after removal: %v", err)
	}
	if res.Tasks != 1 || res.Exported != 0 || res.Skipped != 0 {
		t.Fatalf("sync after removal mismatch: %+v", res)
	}
	if len(s.seen) != 1 {
		t.Fatalf("cache should drop removed task IDs, seen=%v", s.seen)
	}
	fe.setTasks(tasks[:2])
	res, err = s.Sync(context.Background())
	if err != nil {
		t.Fatalf("Sync after re-add: %v", err)
	}
	if res.Tasks != 2 || res.Exported != 1 || len(res.Items) != 1 || fe.exportCalls("a") != 2 {
		t.Fatalf("re-added task should be exported again: res=%+v calls=%+v", res, fe.exportCounts())
	}
}

func TestSyncEngineDiscoveryStates(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{ConfigDir: dir, MaxFiles: 10})

	if _, err := s.Sync(context.Background()); !errors.Is(err, ErrEngineNotRunning) {
		t.Fatalf("missing engine.json error = %v, want ErrEngineNotRunning", err)
	}
	if st := s.Stats(); st.Errors != 0 || st.Runs != 0 {
		t.Fatalf("not-running should not count as an error: %+v", st)
	}

	fe := newFakeEngine(t, "tok", nil, nil)
	writeEngineDiscovery(t, dir, fe.srv, "tok", "grpc")
	if _, err := s.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "传输协议") {
		t.Fatalf("unsupported transport error = %v", err)
	}
	if st := s.Stats(); st.Errors != 1 || st.LastError == "" || st.LastSuccess != 0 {
		t.Fatalf("stats after transport error mismatch: %+v", st)
	}

	writeEngineDiscovery(t, dir, fe.srv, "wrong-token", "http")
	if _, err := s.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "unauthorized") {
		t.Fatalf("auth failure error = %v", err)
	}
	if st := s.Stats(); st.Errors != 2 || st.LastError == "" {
		t.Fatalf("stats after auth failure mismatch: %+v", st)
	}
}
