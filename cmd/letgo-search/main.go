// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

// letgo-search 是独立种子搜索子进程入口。
//
// 它承载 DHT 爬虫、tracker scrape 排序、BEP 9 元数据抓取、RSS 馈源采集、
// 下载引擎 BT 任务元数据同步、SQLite 索引库、Lua 插件聚合与内部 HTTP JSON 服务。只应由托盘进程以
// LETGO_SEARCH_CHILD=1 / LETGO_SEARCH_LISTEN / LETGO_SEARCH_TOKEN /
// LETGO_SEARCH_TRANSPORT 拉起（LETGO_SEARCH_FILTER_ADULT /
// LETGO_SEARCH_FILTER_SPAM 为内置索引入库过滤初值）；直接运行会立刻退出，
// 避免误起第二个实例并发写同一份 search.sqlite。
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"letgo/internal/apppath"
	"letgo/internal/logging"
	"letgo/internal/rpc"
	addrpkg "letgo/internal/rpc/addr"
	"letgo/internal/search/plugin"
	"letgo/internal/search/server"
	"letgo/internal/version"
)

const (
	memoryLimitBytes = 256 << 20
	gcPercent        = 50
)

type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	if msg != "" {
		logging.Println(msg)
	}
	return len(p), nil
}

func defaultConfigPath() string {
	if v := strings.TrimSpace(os.Getenv(rpc.EnvSearchConfigDir)); v != "" {
		return v
	}
	return apppath.DefaultConfigPath()
}

// envFlag 读取 "1"/"0" 形式的环境变量开关；未设置时返回 fallback。
func envFlag(name string, fallback bool) bool {
	switch strings.TrimSpace(os.Getenv(name)) {
	case "":
		return fallback
	case "1", "true", "TRUE", "True":
		return true
	default:
		return false
	}
}

func main() {
	debug.SetMemoryLimit(memoryLimitBytes)
	debug.SetGCPercent(gcPercent)

	configPath := flag.String("config", defaultConfigPath(), "directory for letgo runtime files (db + logs)")
	debugFlag := flag.Bool("debug", false, "log to stderr instead of rotating file")
	flag.Parse()

	if os.Getenv(rpc.EnvSearchChild) != "1" {
		fmt.Fprintln(os.Stderr, "letgo-search: 只能由托盘主进程（letgo）作为子进程拉起；缺少 LETGO_SEARCH_CHILD")
		os.Exit(2)
	}
	listen := strings.TrimSpace(os.Getenv(rpc.EnvSearchListen))
	token := strings.TrimSpace(os.Getenv(rpc.EnvSearchToken))
	transport := strings.ToLower(strings.TrimSpace(os.Getenv(rpc.EnvSearchTransport)))
	if listen == "" || token == "" {
		fmt.Fprintln(os.Stderr, "letgo-search: 缺少 LETGO_SEARCH_LISTEN 或 LETGO_SEARCH_TOKEN")
		os.Exit(2)
	}
	if transport == "" {
		transport = "http"
	}
	if transport != "http" {
		fmt.Fprintf(os.Stderr, "letgo-search: 不支持的传输协议 %q（仅支持 http）\n", transport)
		os.Exit(2)
	}
	listenAddr, err := addrpkg.Parse(listen)
	if err != nil {
		fmt.Fprintf(os.Stderr, "letgo-search: 解析监听地址: %v\n", err)
		os.Exit(2)
	}

	if *debugFlag {
		os.Setenv(logging.EnvDebug, "1")
	}
	childDebug := os.Getenv(logging.EnvDebug) == "1"
	debugEnabled := childDebug || *debugFlag
	logDir := strings.TrimSpace(os.Getenv(logging.EnvLogDir))
	if logDir == "" {
		logDir = *configPath
	}
	if logDir == "" {
		logDir = "."
	}
	logLevel := slog.LevelInfo
	logToStderr := false
	if debugEnabled {
		logLevel = slog.LevelDebug
		if logging.AttachParentConsole() {
			logToStderr = true
		}
	}
	target := logDir
	if logToStderr {
		target = ""
	}
	if err := logging.InitLevel(logLevel, target); err != nil {
		fmt.Fprintf(os.Stderr, "logging init: %v\n", err)
		os.Exit(1)
	}
	defer logging.Close()

	logging.Printf("letgo-search %s pid=%d", version.String(), os.Getpid())

	cfg, err := server.LoadConfig(*configPath, "")
	if err != nil {
		logging.Fatalf("config: %v", err)
	}
	cfg.FilterAdult = envFlag(rpc.EnvSearchFilterAdult, cfg.FilterAdult)
	cfg.FilterSpam = envFlag(rpc.EnvSearchFilterSpam, cfg.FilterSpam)
	if err := plugin.EnsureBuiltin(cfg.PluginDir); err != nil {
		logging.Printf("search: ensure builtin plugin: %v", err)
	}

	stdLogger := log.New(logWriter{}, "", 0)
	svc, err := server.New(cfg, stdLogger)
	if err != nil {
		logging.Fatalf("search: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		_ = svc.Close()
		logging.Fatalf("search: start pipeline: %v", err)
	}

	ln, cleanupListener, err := addrpkg.Listen(listenAddr)
	if err != nil {
		_ = svc.Close()
		logging.Fatalf("search: listen: %v", err)
	}
	defer cleanupListener()

	srv := &http.Server{
		Handler:           svc.Handler(token),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}

	quit := make(chan struct{})
	var quitOnce sync.Once
	requestQuit := func() { quitOnce.Do(func() { close(quit) }) }

	// 托盘关闭 stdin 管道（EOF）或托盘异常退出导致管道关闭时自行优雅退出。
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		requestQuit()
	}()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigs
		requestQuit()
	}()

	serveErr := make(chan error, 1)
	serveDone := make(chan struct{})
	go func() {
		err := srv.Serve(ln)
		if err == http.ErrServerClosed {
			err = nil
		}
		serveErr <- err
		close(serveDone)
	}()
	logging.Printf("search: internal http listening on %s (db=%s plugins=%s)",
		listenAddr.Address, cfg.DBPath, cfg.PluginDir)

	select {
	case <-quit:
		logging.Println("letgo-search: shutdown requested")
	case err := <-serveErr:
		if err != nil {
			logging.Printf("letgo-search: http serve failed: %v", err)
		} else {
			logging.Println("letgo-search: http serve stopped")
		}
	}

	// 先停 HTTP，再停爬虫/抓取器，最后关闭 SQLite。
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logging.Printf("letgo-search: http shutdown: %v", err)
	}
	shutdownCancel()
	cancel()
	select {
	case <-serveDone:
	case <-time.After(2 * time.Second):
	}
	if err := svc.Close(); err != nil {
		logging.Printf("letgo-search: close: %v", err)
	}
	logging.Println("letgo-search: stopped")
}
