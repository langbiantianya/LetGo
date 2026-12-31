# 种子搜索客户端（torrentsearch）

`internal/torrentsearch` 是下载引擎侧的种子搜索客户端：它不直接实现爬虫或插件，
只读取 `<config>/search.json` 发现文件，经本机 unix socket（Windows 回环 TCP）上的
内部 HTTP JSON 接口调用独立子进程 `letgo-search`，把结果归一成契约层 DTO。

## 接口

```go
client := torrentsearch.NewDiscoveryClient(torrentsearch.DiscoveryConfig{
    ConfigDir: configDir,
})
items, err := client.Search(ctx, query, category)
```

- `DiscoveryConfig`：`ConfigDir`（托盘与引擎共用的运行目录）、`WaitTimeout`
  （发现文件/监听就绪等待，默认 2 秒）、`ClientTimeout`（单次搜索请求超时，默认
  20 秒）。
- `Close()` 关闭缓存连接的空闲连接；发现文件中的地址或 token 变化时自动重建连接。
- `Search` 校验关键词非空、分类仅允许 `0 / 100 / 200 / 300 / 400 / 600`（不开放
  500 成人分类），固定 `page_size = 200`，请求 `POST /internal/search`，读取响应体
  上限 8 MiB。
- 搜索服务未启动或发现文件不可用时返回 `ErrSearchNotStarted`（提示在设置 → 实验室
  开启种子搜索）；HTTP 401、其他非 200 与超时分别返回明确错误。
- 插件管理方法：`ListPlugins`（`GET /internal/plugins`）、`ReloadPlugins`
  （`POST /internal/plugins/reload`）、`SetPluginEnabled`（`/internal/plugins/enable`）、
  `DeletePlugin`（`/internal/plugins/delete`）、`ImportPluginZip`
  （`/internal/plugins/import`，原始 zip 字节经 JSON base64 发送），均复用发现文件与
  缓存连接，返回并归一化契约层 `api.SearchPlugin` 清单。
- 兼容旧客户端形态：`Search(ctx, query, category)` 签名与返回的
  `[]api.TorrentSearchItem` 不变，`appservice` 无需感知搜索子进程。

## 依赖边界

| 方向 | 说明 |
| --- | --- |
| 依赖 | `internal/api`、`internal/engineinfo`、`internal/rpc/addr` |
| 被依赖 | `cmd/letgo-engine`、`internal/appservice` |

本包不得依赖 `letgo/internal/search/...` 业务实现；托盘进程也不得依赖本包。边界
由 `internal/searchmgr/boundary_test.go` 校验。

## 测试

```sh
go test -v ./internal/torrentsearch/
```

测试覆盖发现文件读取与等待、HTTP 请求构造与鉴权头、分类校验、非 200 错误处理、
插件管理请求、响应体大小限制以及连接缓存复用。整体流程见
[内置种子搜索引擎](../../docs/search-engine.md)。
