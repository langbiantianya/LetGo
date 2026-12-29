// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain a copy at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

//go:build js

package rpc

import (
	"context"
	"fmt"

	"letgo/internal/rpc/addr"
)

// js/wasm 下浏览器不能监听端口，也没有 gRPC 拨号依赖（不链接 grpc 与
// protobuf 以缩小演示 wasm），gRPC 传输一律报不支持。

func serveGRPC(ctx context.Context, a addr.Addr, token string, h Handler) error {
	return fmt.Errorf("rpc: js/wasm 不支持 gRPC 传输")
}

func dialGRPC(ctx context.Context, a addr.Addr, token string) (Transport, error) {
	return nil, fmt.Errorf("rpc: js/wasm 不支持 gRPC 传输")
}
