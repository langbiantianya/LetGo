// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain a copy at https://mozilla.org/MPL/2.0/.
//
// Copyright (c) 2026 langbiantianya

//go:build !js

package rpc

import (
	"context"

	"letgo/internal/rpc/addr"
	"letgo/internal/rpc/grpcx"
)

// gRPC 传输按平台构建标签接入：js/wasm 演示入口不带 grpcx，整个程序
// 就不会链接 grpc/protobuf，wasm 体积大幅缩小。

func serveGRPC(ctx context.Context, a addr.Addr, token string, h Handler) error {
	return grpcx.Serve(ctx, a, token, h)
}

func dialGRPC(ctx context.Context, a addr.Addr, token string) (Transport, error) {
	return grpcx.Dial(ctx, a, token)
}

// 编译期断言：grpc 传输实现满足 Transport。
var _ Transport = (*grpcx.Client)(nil)
