# 搜索子进程管理（searchmgr）

`internal/searchmgr` 在托盘主进程中管理独立搜索子进程 `letgo-search` 的生命周期与
连接发现。托盘只链接本包，不链接 `internal/search/...` 业务实现。
整体说明见 [内置种子搜索引擎](../../docs/search-engine.md)。

## 职责

- 按设置 `torrent_search` 开关拉起或停止同目录 `letgo-search`；搜索子进程独立于下载
  引擎的空闲释放，只要开关开启就常驻爬虫建档。
- 生成监听地址与随机 token，通过环境变量与 `-config` 传给子进程；等待监听就绪后
  写入 `<config>/search.json` 发现文件（权限 0600，含地址、token、传输、PID 与配置
  目录），供引擎侧 `internal/torrentsearch` 读取。
- 把设置中的成人/垃圾过滤开关同步给子进程：启动时通过环境变量传初值，运行中变化
  时调用 `POST /internal/filter` 热更新，不重启爬虫。
- 子进程异常退出且开关仍开启时按 2s / 5s / 10s 退避重启；稳定运行 30 秒后重置退避。
- 停止时关闭 stdin 管道触发子进程 EOF 优雅退出，8 秒未退出则强杀并回收；清理发现
  文件与 unix socket。

## 依赖边界

| 方向 | 说明 |
| --- | --- |
| 依赖 | `internal/api`、`internal/engineinfo`、`internal/logging`、`internal/rpc`、`internal/rpc/addr` |
| 被依赖 | `main.go`（托盘主进程） |

本包及其调用方（托盘、引擎、`internal/torrentsearch`）都不得依赖
`letgo/internal/search/...`，由 `boundary_test.go` 校验。

## 环境变量

| 环境变量 | 含义 |
| --- | --- |
| `LETGO_SEARCH_CHILD` | `1` 表示当前进程是搜索子进程；缺失时 `letgo-search` 直接退出 |
| `LETGO_SEARCH_LISTEN` | 内部 HTTP 监听地址，`unix:<path>` 或 `tcp:<host:port>` |
| `LETGO_SEARCH_TOKEN` | 内部 HTTP Bearer 鉴权 token |
| `LETGO_SEARCH_TRANSPORT` | 传输协议，目前仅支持 `http`（默认） |
| `LETGO_SEARCH_FILTER_ADULT` | 内置索引入库成人过滤初值（`1` / `0`） |
| `LETGO_SEARCH_FILTER_SPAM` | 内置索引入库垃圾过滤初值（`1` / `0`） |

子进程另接受 `-config <dir>`（托盘会传入）；未传时回退 `LETGO_SEARCH_CONFIG_DIR` 或
默认配置目录。

## 关键时序

| 常量 | 值 | 说明 |
| --- | --- | --- |
| `listenTimeout` | 5 秒 | 等待子进程监听就绪的上限 |
| `stopGrace` | 8 秒 | 关闭 stdin 后等待优雅退出的宽限 |
| `killWait` | 2 秒 | 强杀后等待回收的时间 |
| `pushFilter` 超时 | 3 秒 | 向运行中的子进程下发过滤开关 |
| 重启退避 | 2s / 5s / 10s | 稳定运行达到 30 秒后重新计数 |

`Apply(settings)` 在 `torrent_search` 关闭时调用 `Stop`；开启时记录过滤开关、确保
子进程运行并下发 `/internal/filter`。托盘退出流程在关闭引擎前调用 `Stop`。

## 测试

```sh
go test -v ./internal/searchmgr/
```

测试使用测试二进制自身充当 fake 搜索子进程，覆盖启动/停止、监听就绪、发现文件、
异常退出重启、过滤开关环境变量初值与运行中热更新，以及依赖边界校验。
