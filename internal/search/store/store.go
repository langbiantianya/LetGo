// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// Package store 持久化内置种子搜索引擎的索引记录与流水线计数器。
//
// 数据库使用纯 Go 的 modernc.org/sqlite（无 cgo），独立库文件
// <config>/search.sqlite，WAL 模式、单连接写入。
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

// File 是种子内单个文件的路径与大小。
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Torrent 是一条已索引的种子记录。
type Torrent struct {
	InfoHash  string `json:"info_hash"`
	Name      string `json:"name"`
	TotalSize int64  `json:"total_size"`
	FileCount int    `json:"file_count"`
	Files     []File `json:"files"`
	CreatedAt int64  `json:"created_at"`
	// Alias 是 RSS 馈源上的发布标题；搜索时与 name 一起匹配，展示时优先使用。
	Alias string `json:"alias,omitempty"`
}

// Store 封装 SQLite 数据库句柄。
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS torrents (
	info_hash  TEXT PRIMARY KEY,
	name       TEXT NOT NULL,
	total_size INTEGER NOT NULL,
	file_count INTEGER NOT NULL,
	files      BLOB NOT NULL,
	created_at INTEGER NOT NULL,
	alias      TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS stats (
	key   TEXT PRIMARY KEY,
	value INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_torrents_created
	ON torrents(created_at DESC);`

// Open 打开（必要时创建）数据库并确保表结构存在。
func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite 单写者；保持单连接避免写锁竞争。
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Upsert 插入一条种子记录；相同 info_hash 已存在时忽略。
func (s *Store) Upsert(t Torrent) error {
	files := t.Files
	if files == nil {
		files = []File{}
	}
	fj, err := json.Marshal(files)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT OR IGNORE INTO torrents (info_hash, name, total_size, file_count, files, created_at, alias)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.InfoHash, t.Name, t.TotalSize, t.FileCount, []byte(fj), t.CreatedAt, t.Alias)
	return err
}

// UpsertEngine 写入从下载引擎种子元数据导入的记录。同名 infohash 已存在
// 时更新名称、体积、文件数与文件列表，但保留原有的加入时间与 RSS 别名。
func (s *Store) UpsertEngine(t Torrent) error {
	files := t.Files
	if files == nil {
		files = []File{}
	}
	fj, err := json.Marshal(files)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO torrents (info_hash, name, total_size, file_count, files, created_at, alias)
		 VALUES (?, ?, ?, ?, ?, ?, '')
		 ON CONFLICT(info_hash) DO UPDATE SET
		   name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE torrents.name END,
		   total_size = excluded.total_size,
		   file_count = excluded.file_count,
		   files = excluded.files`,
		t.InfoHash, t.Name, t.TotalSize, t.FileCount, []byte(fj), t.CreatedAt)
	return err
}

// SetAlias 为已索引种子写入 RSS 发布标题，返回该种子是否已存在。
func (s *Store) SetAlias(infoHash, alias string) (bool, error) {
	res, err := s.db.Exec(`UPDATE torrents SET alias = ? WHERE info_hash = ?`, alias, infoHash)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

const maxKeywords = 8

const selectCols = `SELECT info_hash, IIF(alias <> '', alias, name),
	total_size, file_count, files, created_at, alias FROM torrents`

// Search 查找 name 或 alias 包含全部空格分隔关键词（AND 语义）的种子，
// 最新在前。空查询返回最新加入的条目。page 从 1 开始，pageSize 必须 > 0。
func (s *Store) Search(ctx context.Context, query string, page, pageSize int) (items []Torrent, total int, err error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 200
	}
	where, args := "", []interface{}{}
	keywords := strings.Fields(query)
	if len(keywords) > maxKeywords {
		keywords = keywords[:maxKeywords]
	}
	if len(keywords) > 0 {
		var conds []string
		for _, kw := range keywords {
			conds = append(conds, "(name LIKE ? ESCAPE '\\' OR alias LIKE ? ESCAPE '\\')")
			like := "%" + escapeLike(kw) + "%"
			args = append(args, like, like)
		}
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM torrents`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := selectCols + where + ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, q, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		return nil, 0, err
	}
	items, err = scanTorrents(rows)
	return items, total, err
}

// Latest 返回最新加入的一页种子，不做全表计数。
func (s *Store) Latest(ctx context.Context, page, pageSize int) ([]Torrent, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 200
	}
	rows, err := s.db.QueryContext(ctx,
		selectCols+` ORDER BY created_at DESC LIMIT ? OFFSET ?`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, err
	}
	return scanTorrents(rows)
}

func scanTorrents(rows *sql.Rows) (items []Torrent, err error) {
	defer rows.Close()
	for rows.Next() {
		var t Torrent
		var fb []byte
		if err := rows.Scan(&t.InfoHash, &t.Name, &t.TotalSize, &t.FileCount, &fb, &t.CreatedAt, &t.Alias); err != nil {
			return nil, err
		}
		if len(fb) > 0 {
			if err := json.Unmarshal(fb, &t.Files); err != nil {
				return nil, err
			}
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

// IncrStat 原子累加命名计数器。
func (s *Store) IncrStat(key string, delta int64) error {
	_, err := s.db.Exec(
		`INSERT INTO stats (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = value + excluded.value`, key, delta)
	return err
}

// Stats 返回全部流水线计数器。
func (s *Store) Stats(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM stats`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]int64{}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

// Count 返回已存储的种子数量。
func (s *Store) Count(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM torrents`).Scan(&n)
	return n, err
}

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
