// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"letgo/internal/api"
)

const (
	maxRequestBytes       = 1 << 20
	maxPluginRequestBytes = 8 << 20
)

// SearchRequest 是 POST /internal/search 的请求体。
type SearchRequest struct {
	Query    string `json:"query"`
	Category int    `json:"category"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

type searchResponse struct {
	Results []api.TorrentSearchItem `json:"results"`
}

type reloadResponse struct {
	OK      bool               `json:"ok"`
	Plugins []api.SearchPlugin `json:"plugins,omitempty"`
}

type pluginEnableRequest struct {
	File    string `json:"file"`
	Enabled bool   `json:"enabled"`
}

type pluginFileRequest struct {
	File string `json:"file"`
}

type pluginImportRequest struct {
	Data []byte `json:"data"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// Handler 返回带 Bearer token 鉴权的内部 HTTP JSON 接口。
func (s *Service) Handler(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token) {
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "unauthorized"})
			return
		}
		switch r.URL.Path {
		case "/internal/search":
			s.handleSearch(w, r)
		case "/internal/stats":
			s.handleStats(w, r)
		case "/internal/healthz":
			if r.Method != http.MethodGet {
				writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		case "/internal/plugins":
			s.handlePluginsList(w, r)
		case "/internal/plugins/reload":
			s.handleReload(w, r)
		case "/internal/plugins/enable":
			s.handlePluginEnable(w, r)
		case "/internal/plugins/delete":
			s.handlePluginDelete(w, r)
		case "/internal/plugins/import":
			s.handlePluginImport(w, r)
		case "/internal/filter":
			s.handleFilter(w, r)
		default:
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "not found"})
		}
	})
}

func authorized(r *http.Request, token string) bool {
	if token == "" {
		return false
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		return false
	}
	got := strings.TrimPrefix(auth, prefix)
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var req SearchRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "request body too large"})
			return
		}
		if !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
			return
		}
	}
	results, err := s.Search(r.Context(), req.Query, req.Category, req.Page, req.PageSize)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
		return
	}
	if results == nil {
		results = []api.TorrentSearchItem{}
	}
	writeJSON(w, http.StatusOK, searchResponse{Results: results})
}

func (s *Service) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, s.Stats(r.Context()))
}

func (s *Service) pluginCatalog() []api.SearchPlugin {
	infos := s.plugins.Catalog()
	out := make([]api.SearchPlugin, 0, len(infos))
	for _, info := range infos {
		cats := info.Categories
		if cats == nil {
			cats = []int{}
		}
		out = append(out, api.SearchPlugin{
			File:        info.File,
			ID:          info.ID,
			Name:        info.Name,
			Version:     info.Version,
			Description: info.Description,
			Categories:  cats,
			Enabled:     info.Enabled,
			Error:       info.Error,
		})
	}
	return out
}

func (s *Service) handlePluginsList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, api.SearchPluginsResult{Plugins: s.pluginCatalog()})
}

func (s *Service) handleReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	s.plugins.Reload()
	writeJSON(w, http.StatusOK, reloadResponse{OK: true, Plugins: s.pluginCatalog()})
}

// decodePluginBody 解析插件管理请求体；超限返回 413，格式错误返回 400。
func decodePluginBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxPluginRequestBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "request body too large"})
			return false
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return false
	}
	return true
}

func (s *Service) handlePluginEnable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	var req pluginEnableRequest
	if !decodePluginBody(w, r, &req) {
		return
	}
	if err := s.plugins.SetEnabled(req.File, req.Enabled); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, api.SearchPluginsResult{Plugins: s.pluginCatalog()})
}

func (s *Service) handlePluginDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	var req pluginFileRequest
	if !decodePluginBody(w, r, &req) {
		return
	}
	if err := s.plugins.Delete(req.File); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, api.SearchPluginsResult{Plugins: s.pluginCatalog()})
}

func (s *Service) handlePluginImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	var req pluginImportRequest
	if !decodePluginBody(w, r, &req) {
		return
	}
	imported, err := s.plugins.ImportZip(req.Data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	if imported == nil {
		imported = []string{}
	}
	writeJSON(w, http.StatusOK, api.SearchPluginImportZipResult{
		Imported: imported,
		Plugins:  s.pluginCatalog(),
	})
}

// FilterRequest 是 POST /internal/filter 的请求体。
type FilterRequest struct {
	Adult bool `json:"adult"`
	Spam  bool `json:"spam"`
}

func (s *Service) handleFilter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	var req FilterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "request body too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	s.SetFilter(req.Adult, req.Spam)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "adult": req.Adult, "spam": req.Spam})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
