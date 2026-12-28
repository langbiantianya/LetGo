// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package scheduler

import (
	"os"
	"path/filepath"
	"testing"

	"lgo_download_manager/internal/protocol"
	"lgo_download_manager/internal/store"
)

// TestDeleteCanKeepDownloadedFiles 验证删除任务时可以选择保留磁盘文件。
func TestDeleteCanKeepDownloadedFiles(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "lgdm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := New(st)

	keepPath := filepath.Join(dir, "keep.bin")
	if err := os.WriteFile(keepPath, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	tk, err := sc.Add(AddTaskInput{
		URL: "https://example.com/keep.bin", SavePath: keepPath,
		Protocol: protocol.ProtoHTTP,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := sc.Delete(tk.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keepPath); err != nil {
		t.Fatalf("仅删除任务时文件应保留: %v", err)
	}
	if _, err := st.GetTask(tk.ID); err == nil {
		t.Fatal("任务记录应已删除")
	}

	removePath := filepath.Join(dir, "remove.bin")
	if err := os.WriteFile(removePath, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	tk2, err := sc.Add(AddTaskInput{
		URL: "https://example.com/remove.bin", SavePath: removePath,
		Protocol: protocol.ProtoHTTP,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := sc.Delete(tk2.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(removePath); !os.IsNotExist(err) {
		t.Fatalf("同时删除文件时文件应被删除, stat err = %v", err)
	}
}

// TestDeleteFileLostOnlyRemovesTaskRecord 验证文件丢失任务即使传 deleteFiles=true
// 也只移除任务记录：原数据早已丢失，同路径后来出现的同名文件/目录不能误删。
func TestDeleteFileLostOnlyRemovesTaskRecord(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "lgdm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := New(st)

	// HTTP 任务：标记 FileLost 后，同路径又出现了无关的同名文件。
	httpPath := filepath.Join(dir, "same-name.bin")
	tk, err := sc.Add(AddTaskInput{
		URL: "https://example.com/same-name.bin", SavePath: httpPath,
		Protocol: protocol.ProtoHTTP,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateTaskProgress(tk.ID, 100, nil, store.TaskStatus.FileLost, "文件已丢失"); err != nil {
		t.Fatal(err)
	}
	unrelated := []byte("new unrelated content")
	if err := os.WriteFile(httpPath, unrelated, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sc.Delete(tk.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetTask(tk.ID); err == nil {
		t.Fatal("FileLost HTTP 任务记录应已删除")
	}
	if got, err := os.ReadFile(httpPath); err != nil || string(got) != string(unrelated) {
		t.Fatalf("FileLost 任务不应删除同路径文件: err=%v content=%q", err, got)
	}

	// BT 任务：SavePath 是目录，FileLost 后目录被重新创建且有内容，也不能整体删除。
	btDir := filepath.Join(dir, "bt-dir")
	bt, err := sc.Add(AddTaskInput{
		URL:      "magnet:?xt=urn:btih:0000000000000000000000000000000000000000",
		SavePath: btDir, Protocol: protocol.ProtoBT,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateTaskProgress(bt.ID, 0, nil, store.TaskStatus.FileLost, "文件已丢失"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(btDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(btDir, "unrelated.dat")
	if err := os.WriteFile(inner, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sc.Delete(bt.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetTask(bt.ID); err == nil {
		t.Fatal("FileLost BT 任务记录应已删除")
	}
	if _, err := os.Stat(inner); err != nil {
		t.Fatalf("FileLost BT 任务不应删除同路径目录内容: %v", err)
	}
}
