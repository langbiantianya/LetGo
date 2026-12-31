# 内置种子搜索实现（search）

`internal/search` 是独立搜索子进程 `cmd/letgo-search` 的业务实现集合。托盘与下载引擎
**不链接**本目录下的任何包：托盘只经 `internal/searchmgr` 管理进程，引擎只经
`internal/torrentsearch` 调用内部 HTTP 接口。整体说明见
[内置种子搜索引擎](../../docs/search-engine.md)。

## 包结构

| 包 | 职责 |
| --- | --- |
| `server` | 编排 DHT/RSS 流水线、聚合搜索、Lua 插件调用、内部 HTTP JSON 接口、统计与配置加载 |
| `crawler` | DHT 节点（BEP 5 / BEP 51），被动观察与主动采样发现 infohash，内存去重 |
| `scraper` | BEP 15 UDP scrape，按做种数优先排队后交给元数据抓取器 |
| `metadata` | BEP 9 元数据抓取 worker 池（禁用载荷存储与传输）与 `.torrent` 解析 |
| `enginesync` | 读取 `engine.json`，从下载引擎导出 BT 任务元数据并缓存已同步任务 |
| `feeds` | 用户配置的 RSS 馈源轮询与 infohash/标题解析，馈源条目走独立元数据抓取器 |
| `store` | `search.sqlite` 持久化（`torrents` 与 `stats` 表，WAL、单连接；支持引擎元数据更新并保留别名/加入时间） |
| `filter` | 成人/垃圾内容入库过滤（实验室折叠子选项按需开启；词表内嵌） |
| `plugin` | gopher-lua 插件运行时、沙箱、HTTP/JSON/URL/日志宿主 API、插件清单/启停/删除/ZIP 导入与内嵌 `apibay.lua` |

## 流水线

```text
crawler.Infohashes
  ├── scraper（可选，按做种数排序）
  └── metadata.Fetcher ──┐
                        ├──► server.onRecord（过滤 → store.Upsert）
feeds.Service.Out ──────┤
  └── feed metadata ─────┘
letgo-engine（运行中，http）
  → enginesync（engine.json → list / export_torrent → metadata.ParseTorrent）
  → server.SyncEngine → store.UpsertEngine（绕过入库过滤）
```

- `server.DefaultConfig` 每次调用都会按当前 CPU 与物理内存计算默认
  `samplers` / `meta_workers` / `feed_workers`（公式见
  [配置说明](../../docs/search-engine.md#配置search-configjson)）；`LoadConfig` 读取
  `<config>/search-config.json` 时仅覆盖显式出现的字段。
- `feeds` 默认值为空列表，不内置任何 RSS 源；`feeds_enabled` 默认开启但无源时不发
  请求，用户添加 `feeds` 后自动轮询。
- `onRecord` 依次检查 RSS 别名、执行启用的成人/垃圾过滤、写入 SQLite；重复
  infohash 被忽略（`INSERT OR IGNORE`），成功入库累加 `fetched`。
- `SyncEngine` 在 `Start` 后按 `engine_sync_interval` 周期执行并可手动调用；导出的
  BT 任务按任务 ID 缓存，失败条目下轮重试，写入用 `UpsertEngine` 更新元数据但保留
  已有别名与加入时间，并累加 `engine_synced`。
- `Search` 在 `category == 0` 时合并本地索引与插件，非 0 时只查插件；按大写
  infohash 去重（保留做种数更高/加入时间更新者），按 seeders、added 降序排序并限制
  条数；磁力链接统一用配置的 tracker 列表生成。
- `plugin.Manager` 并发调用所有启用的 `*.lua`：按文件 mtime+size 缓存编译结果，文件
  变化自动重载；停用插件以 `*.lua.disabled` 存放且不参与搜索；每个插件独立 LState、
  超时与 panic 隔离，只暴露受限标准库与宿主 API。`Catalog` / `SetEnabled` / `Delete`
  管理插件目录，`ImportZip` 校验并原子安装本地插件包。

## 配置与接口

`search-config.json` 字段、默认资源公式、内部 HTTP 接口（鉴权、`/internal/search`、
`/internal/stats`、`/internal/healthz`、`/internal/plugins*`、`/internal/filter`）、
Lua 插件 API、插件管理界面与 ZIP 导入限制、过滤规则与排障见
[内置种子搜索引擎](../../docs/search-engine.md)。

## 测试

```sh
go test ./internal/search/...
```

各子包均有单元测试：`crawler` 的采样/去重、`scraper` 的优先级、`metadata` 的抓取
超时与防护、`feeds` 的解析/重试/别名、`filter` 的判定规则、`store` 的查询、
`plugin` 的沙箱与错误隔离、`enginesync` 的引擎发现/导出/缓存/错误统计、`server`
的聚合/过滤/引擎元数据同步/内部 HTTP 与配置默认值。
