// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package apppath 统一解析 LetGo 各进程共用的默认配置目录。
package apppath

import (
	"os"
	"path/filepath"
	"runtime"
)

const (
	// DirName 是默认配置目录名（同时用于日志目录与运行时目录）。
	DirName = "letgo"
	// LegacyDirName 是改名前 lgo_download_manager 使用的默认配置目录名。
	LegacyDirName = "lgo_download_manager"
	// DBName 是主数据库文件名。
	DBName = "letgo.sqlite"
	// LegacyDBName 是改名前主数据库的文件名。
	LegacyDBName = "lgdm.sqlite"
)

// DefaultConfigPath 返回默认配置目录（SQLite 数据库与日志都落在它里面）。
//
// 首次从旧版升级时，如果新目录还不存在而旧目录 ~/.config/lgo_download_manager
// （Windows 为 %LOCALAPPDATA%\lgo_download_manager）存在，会尽力原子重命名为
// letgo，并把其中的 lgdm.sqlite 改名为 letgo.sqlite。若目录重命名失败（例如
// 跨文件系统或权限受限），直接沿用旧目录，保证托盘、引擎与 TUI 仍读写同一份配置。
func DefaultConfigPath() string {
	return defaultConfigPath(runtime.GOOS, os.Getenv("LOCALAPPDATA"), userHome())
}

func userHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func defaultConfigPath(goos, localAppData, home string) string {
	newDir, legacyDir := candidateDirs(goos, localAppData, home)
	if legacyDir == "" {
		return newDir
	}
	if info, err := os.Stat(newDir); err == nil && info.IsDir() {
		migrateLegacyDB(newDir)
		return newDir
	}
	if info, err := os.Stat(legacyDir); err != nil || !info.IsDir() {
		return newDir
	}
	// 新目录尚不存在、旧目录存在：优先整体改名，避免遗留两份配置。
	if err := os.MkdirAll(filepath.Dir(newDir), 0o755); err == nil {
		if err := os.Rename(legacyDir, newDir); err == nil {
			migrateLegacyDB(newDir)
			return newDir
		}
	}
	// 改名失败时回退到旧目录；若里面仍是旧库名则同步改名失败也能照常打开。
	migrateLegacyDB(legacyDir)
	return legacyDir
}

func candidateDirs(goos, localAppData, home string) (newDir, legacyDir string) {
	if goos == "windows" {
		if localAppData != "" {
			return filepath.Join(localAppData, DirName), filepath.Join(localAppData, LegacyDirName)
		}
	}
	if home != "" {
		base := filepath.Join(home, ".config")
		return filepath.Join(base, DirName), filepath.Join(base, LegacyDirName)
	}
	return ".", ""
}

// migrateLegacyDB 在 dir 内尚无新库而旧库仍在时，把旧库及 WAL/SHM 一并改名。
func migrateLegacyDB(dir string) {
	src := filepath.Join(dir, LegacyDBName)
	dst := filepath.Join(dir, DBName)
	if _, err := os.Stat(dst); err == nil {
		return
	} else if !os.IsNotExist(err) {
		return
	}
	if info, err := os.Stat(src); err != nil || info.IsDir() {
		return
	}
	if err := os.Rename(src, dst); err != nil {
		return
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		oldSidecar := src + suffix
		newSidecar := dst + suffix
		if _, err := os.Stat(oldSidecar); err == nil {
			_ = os.Rename(oldSidecar, newSidecar)
		}
	}
}
