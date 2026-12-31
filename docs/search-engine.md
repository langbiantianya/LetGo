# 内置种子搜索引擎

LetGo 内置一个独立的种子搜索子进程 `letgo-search`：它通过 DHT 爬虫与用户添加的 RSS
馈源建立本地 SQLite 索引，同时加载 Lua 插件聚合外部站点结果。搜索入口在设置 →
实验室中默认关闭，开启后主界面工具栏显示种子搜索图标。RSS 默认没有馈源，需要用户
自行在配置文件中添加。

## 进程与依赖边界

搜索子进程不随下载引擎空闲释放，也不占托盘常驻内存：

```text
托盘主进程 letgo（常驻）
  ├── searchmgr ──环境变量/发现文件──► letgo-search（按 TorrentSearch 开关常驻）
  │                                       ├── DHT crawler（BEP 5 / BEP 51）
  │                                       ├── scraper（BEP 15 tracker scrape）
  │                                       ├── metadata fetcher（BEP 9）
  │                                       ├── RSS feeds + 馈源专属 metadata fetcher
  │                                       ├── 下载引擎元数据同步（读取 engine.json → list/export_torrent）
  │                                       ├── SQLite 索引 <config>/search.sqlite
  │                                       ├── Lua 插件运行时（<config>/search-plugins/*.lua）
  │                                       └── 内部 HTTP JSON 服务（unix socket / Windows 回环 TCP）
  └── enginemgr ──► letgo-engine
                       ├── torrentsearch.DiscoveryClient ──读 search.json──► letgo-search
                       └── 运行期间写 engine.json ◄── letgo-search 同步 BT 任务元数据

UI / Web / 远程 Web
  → RPC search_torrents
  → appservice（引擎进程）
  → torrentsearch.DiscoveryClient
  → letgo-search POST /internal/search
```

- 托盘只链接 `internal/searchmgr`，不链接 `internal/search/...` 业务实现；
  下载引擎只链接客户端 `internal/torrentsearch`，同样不链接搜索业务实现。
  依赖边界由 `internal/searchmgr/boundary_test.go` 校验。
- `letgo-search` 只能由托盘以 `LETGO_SEARCH_CHILD=1` 拉起；直接运行会立即退出，
  避免误起第二个实例并发写同一份 `search.sqlite`。
- 搜索子进程独立于下载引擎生命周期：只要设置 `torrent_search` 开启，即使引擎
  因空闲被释放，爬虫仍继续建档；关闭开关或托盘退出时才停止。
- 下载引擎运行期间（存在 `<config>/engine.json` 且传输为 `http`），搜索子进程会
  周期读取引擎的 BT 任务列表并导出 `.torrent` 元数据写入本地索引；引擎空闲退出后
  已导入记录仍保留在 `search.sqlite` 中。

## 启用与搜索

- 设置 → 实验室 →「BT 种子搜索」（`torrent_search`）控制搜索子进程与搜索入口；
  默认关闭。开启后桌面端与 Web 端工具栏都会出现搜索图标，点击进入整窗搜索页。
- 搜索页支持关键词与一级分类：全部（0）、音频（100）、视频（200）、应用（300）、
  游戏（400）、其他（600）；不提供 500（成人）分类入口，客户端会拒绝该分类码。
- 分类为 0 时同时查询本地索引与所有已加载插件；分类非 0 时只查询插件，因为本地
  DHT 索引不保存分类信息。
- 结果按做种数降序、加入时间降序排序，按 info_hash 去重，最多返回 200 条；磁力
  链接由搜索服务端用配置的 tracker 列表统一生成。可直接用结果新建下载任务或复制
  磁力链接。
- 搜索开关关闭时 `search_torrents` 返回错误；搜索子进程尚未就绪时错误提示在设置 →
  实验室中开启种子搜索。

### 实验室折叠子选项：入库过滤

实验室「BT 种子搜索」下有一个默认折叠的子分组，包含两个默认关闭的开关：

| 设置字段 | 默认值 | 作用 |
| --- | --- | --- |
| `torrent_search_adult_filter` | `false` | 内置 DHT/RSS 索引在入库前过滤成人内容特征 |
| `torrent_search_spam_filter` | `false` | 内置 DHT/RSS 索引在入库前过滤垃圾内容特征 |

- 过滤只作用于内置索引的**新入库记录**：在线记录不会被追溯清理，也不影响 Lua 插件
  返回的结果。RSS 发布标题（展示别名）会与种子名称一起判定。
- 成人过滤覆盖关键词（短 ASCII 词按词边界匹配、CJK/长词按子串匹配并支持例外短语）、
  成人域名、JAV 番号与厂牌特征以及仅出现在名称中的信号词；垃圾过滤覆盖空标题/无
  字母数字、超长标题、关键词堆砌、非字母数字比例过高、总体积异常（≤0 或 >20 TiB）、
  文件数异常（>20000）以及随机文件名比例过高等启发式。不包含最小体积门槛。
- 托盘启动子进程时通过 `LETGO_SEARCH_FILTER_ADULT` / `LETGO_SEARCH_FILTER_SPAM`
  传入初值；运行中修改开关由 `searchmgr` 调用 `POST /internal/filter` 热更新，不重启
  爬虫。被丢弃的记录分别计入索引统计 `adult_filtered`、`spam_filtered`。

## 采集流水线

```text
DHT 发现 (BEP 5 / BEP 51)
  → 可选 scrape 排序 (BEP 15)
  → 元数据抓取 (BEP 9，无载荷下载)
  → onRecord（过滤 → SQLite Upsert）
用户 RSS 馈源
  → 解析 infohash 与发布标题
  → 馈源专属元数据抓取器（独立 worker 池，不与 DHT 积压抢队列）
  → onRecord（写入别名，搜索与展示优先使用发布标题）
下载引擎 BT 任务（运行中且传输为 http）
  → 读取 engine.json → POST /letgo.v1.DownloadService/list 与 export_torrent
  → metadata.ParseTorrent → store.UpsertEngine（保留已有 alias/created_at）
```

- **DHT 爬虫**：UDP 监听（默认随机端口），监听 `get_peers` / `announce_peer` 与
  BEP 51 `sample_infohashes`，并按路由表与随机目标主动扩大节点池；内存中去重约
  26 万个 infohash。采样并发数默认按硬件计算（见下文）。
- **scraper**：BEP 15 UDP scrape，一次批次最多约 70 个 infohash，按做种数降序排队到
  元数据抓取器；零做种条目排在后面，空闲时仍会尝试。只使用 `udp://` tracker，没有
  可用 UDP tracker 时自动禁用 scrape，发现流直接进入元数据抓取。
- **元数据抓取**：使用禁用存储的独立 torrent 客户端只拉取 info 元数据，不下载或
  上传载荷；每个种子最多保留 50 个文件条目，超时与 worker 数可配置。
- **RSS 馈源**：每个条目提取 `<nyaa:infoHash>` 或 enclosure/link 中的磁力
  `urn:btih:`（支持 40 位 hex 与 32 位 base32），归一为小写 hex；发布标题写入索引
  `alias` 字段，搜索时与 `name` 一起匹配，展示时优先使用。失败条目 6 小时后重试、
  最多 3 次；长期未出现的记录 7 天后清理；响应体上限 8 MiB。可选
  `feed_keyword_url`（带一个 `%s` 占位符）与 `feed_keywords` 用于关键字 RSS 查询。
- **下载引擎元数据同步**：默认开启，按 `engine_sync_interval`（默认 15 秒）读取
  `<config>/engine.json`，通过本机 HTTP JSON RPC 调用引擎的 `list` 与
  `export_torrent`，只处理 BT 任务（含空 `protocol` 但 URL 为磁力/种子的历史任务）。
  成功导出的任务按任务 ID 在进程内缓存，任务未删除前不重复导出；尚未拿到元数据的
  磁力任务会跳过并在下次轮询重试。引擎未运行或使用非 `http` 传输时静默跳过/记录
  错误，不影响爬虫和其他索引来源。导出的记录绕过成人/垃圾入库过滤（用户自己的
  任务不丢弃）；同名 infohash 已由 DHT/RSS 入库时更新种子名称、体积、文件数与文件
  列表，但保留原有加入时间与 RSS 别名。每成功写入一条累加计数器 `engine_synced`。
- **SQLite 索引**：`<config>/search.sqlite`，WAL 模式、单连接写入，包含 `torrents`
  与 `stats` 两张表。查询按空格分词（最多 8 个关键词，AND 语义，LIKE 转义）匹配
  `name` 或 `alias`，按加入时间倒序；空查询返回最新记录。删除该文件即可重建索引。

## Lua 插件

`<config>/search-plugins/` 下的 `*.lua` 文件（启用）与 `*.lua.disabled` 文件（停用）
会在每次搜索时扫描；文件 mtime 或大小变化时自动重新编译，也可通过
`POST /internal/plugins/reload` 清空缓存。目录不存在时搜索子进程首次启动会写入内嵌的
`apibay.lua`（目录已存在则不覆盖），用户可自由修改、删除或新增插件。

### 插件管理界面

设置 → 实验室开启「BT 种子搜索」后，桌面端（mygo）与远程 Web 首页的实验室页都会显示
「搜索插件」管理区，两边能力一致：

- 列出插件目录内的全部插件（含停用与编译失败条目），显示名称、版本、文件、说明、
  启用状态与加载错误；编译失败不影响列表展示与错误定位。
- 启用/停用：通过把文件重命名为 `<name>.lua` 与 `<name>.lua.disabled` 持久化；停用的
  插件不参与搜索与加载计数，重复启停幂等。
- 删除：确认后移除启用或停用状态的文件。
- 重新加载：调用搜索子进程重扫插件目录并刷新清单。
- 导入本地 ZIP：选择 `.zip` 压缩包后经 RPC 传给引擎，由搜索子进程校验并安装。ZIP
  可包含目录结构，只需包含至少一个 `.lua` 文件；非 `.lua` 条目忽略，插件平铺安装到
  插件目录，同名插件会被覆盖并重新启用（同时移除旧的 `.lua.disabled`）。限制：ZIP
  原始大小 ≤ 4 MiB、条目数 ≤ 64、单个 `.lua` ≤ 1 MiB、解压后总 Lua 内容 ≤ 4 MiB；
  拒绝符号链接、重名文件、非法文件名与校验失败的 Lua；全部校验通过后才写入（逐文件写临时文件后重命名）。
- 管理操作经引擎侧 `torrentsearch.DiscoveryClient` 调用搜索子进程内部 HTTP 接口，
  对应 RPC 方法：`search_plugins_list`、`search_plugins_reload`、
  `search_plugin_set_enabled`、`search_plugin_delete`、`search_plugin_import_zip`。
  导入的 ZIP 字节作为 `[]byte` 经 JSON base64 或 protobuf `bytes` 传输；RPC 层为导入
  单独把 HTTP 请求体上限放宽到 8 MiB，并为 gRPC 服务端设置 8 MiB 接收上限。

插件结构：

```lua
plugin = {
  id = "apibay",
  name = "apibay.org",
  version = "1.0.0",
  description = "The Pirate Bay 公开 JSON 接口",
  categories = {0, 100, 200, 300, 400, 600},
}

function search(query, opts)
  -- query: 搜索关键词；opts = { category = 200, page = 1 }
  local resp, err = http.get("https://example.test/q?q=" .. url.escape(query), {
    headers = { ["User-Agent"] = "LetGo-Search/1.0" },
  })
  if err then return nil, err end
  if resp.status ~= 200 then return nil, "HTTP " .. tostring(resp.status) end
  local rows = json.decode(resp.body)
  -- 返回结果数组；字段：info_hash, name, size, seeders, leechers, added,
  -- category, num_files, status
  return rows
end
```

- `search(query, opts)` 必须返回结果数组；也可返回第二个值作为错误信息。每条结果要求
  `info_hash` 为 40 位十六进制且非全零，统一转大写；缺 `name` 时以 hash 兜底；
  单插件最多采纳 `plugin_max_results` 条。
- 沙箱只开放基础、表、字符串、数学与协程库，移除 `dofile` / `loadfile` / `load` /
  `loadstring` / `require` / `module` / `newproxy`；不开放 `io`、`os`、`debug`、
  `package` 与命令执行能力。
- 宿主 API：
  - `http.get(url[, opts])`、`http.post(url, body[, opts])`：返回 `{status, body,
    headers}` 或 `nil, err`；`opts` 支持 `headers`（表）与 `timeout`（秒）；默认
    单个请求超时 10 秒，响应体上限 8 MiB，默认 User-Agent 为 `LetGo-Search/1.0`。
    配置 `proxy_url` 时插件 HTTP 请求走该代理；未配置时使用环境代理。
  - `json.decode(str)`、`json.encode(value)`。
  - `url.escape(str)`、`url.unescape(str)`。
  - `log.info/warn/error(...)` 与 `print(...)` 写入搜索子进程日志。
- 每个插件在独立 goroutine 与独立 Lua 状态中并发执行，带单插件超时、整体搜索超时、
  panic 恢复与错误隔离；单个插件失败或超时只计入统计与日志，不影响本地索引和其他
  插件结果。

## 配置（`search-config.json`）

配置文件为 `<config>/search-config.json`，可选；文件不存在时全部使用默认值，显式
字段覆盖默认值，非法 JSON 会让搜索子进程启动失败。时长字段接受 `"45s"` 形式的字符串
或数字秒数；`plugin_dir` 的相对路径相对于配置目录解析。

**默认资源参数在每次启动时按当前机器硬件保守计算**，不会写回配置文件；配置中显式
填写的正整数/非零值优先。搜索是后台附加功能，默认只使用约 1/4 的 CPU 与内存份额并
设置较低上限，大部分系统资源保留给系统和用户。设逻辑 CPU 数为 `c`（至少 1），物理
内存为 `m` GiB（探测失败按 4 GiB，夹取到 1–64 GiB）：

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `crawler_enabled` | `true` | 是否启动 DHT 爬虫 |
| `dht_port` | `0` | DHT UDP 监听端口，0 表示随机 |
| `samplers` | `clamp(c/4, 1, 4)` | BEP 51 并发采样协程数 |
| `meta_workers` | `min(clamp(c/4, 2, 16), clamp(m/4, 2, 16))` | 元数据抓取 worker 数 |
| `meta_timeout` | `"45s"` | 单个种子元数据抓取超时 |
| `max_files` | `50` | 每个种子最多保留的文件条目数 |
| `scrape_enabled` | `true` | 是否用 BEP 15 scrape 按做种数排序 |
| `trackers` | 16 个公开 tracker | 用于 scrape 与生成磁力链接的 announce 列表 |
| `feeds_enabled` | `true` | 是否启动 RSS 轮询器；`feeds` 为空时不抓取任何源 |
| `feeds` | `[]` | **默认没有馈源**，由用户自行填写 RSS URL 列表 |
| `feed_keyword_url` | `""` | 带一个 `%s` 占位符的关键字 RSS 模板；为空关闭关键字查询 |
| `feed_keywords` | `[]` | 关键字 RSS 查询词列表 |
| `feed_interval` | `"30m"` | RSS 轮询间隔 |
| `feed_workers` | `min(clamp(c/8, 1, 8), clamp(m/8, 1, 8))` | 馈源专属元数据抓取 worker 数 |
| `feed_meta_timeout` | `"90s"` | 馈源种子元数据抓取超时 |
| `engine_sync_enabled` | `true` | 是否周期从运行中的下载引擎拉取 BT 任务元数据补全索引 |
| `engine_sync_interval` | `"15s"` | 下载引擎元数据同步轮询间隔 |
| `plugin_dir` | `<config>/search-plugins` | Lua 插件目录 |
| `plugin_timeout` | `"10s"` | 单插件单次搜索超时 |
| `plugin_max_results` | `200` | 单插件最大采纳结果数 |
| `search_timeout` | `"15s"` | 单次聚合搜索总超时 |
| `max_results` | `200` | 聚合结果上限（同时限制单个请求的 `page_size`） |
| `proxy_url` | `""` | Lua 插件 HTTP 请求使用的代理 |
| `filter_adult` | `false` | 内置索引入库时过滤成人内容（设置页开关优先覆盖） |
| `filter_spam` | `false` | 内置索引入库时过滤垃圾内容（设置页开关优先覆盖） |

示例（只添加自己的 RSS 馈源）：

```json
{
  "feeds": [
    "https://example.org/rss.xml"
  ]
}
```

搜索子进程在 `main` 中设置 256 MiB 软内存上限与 `GC=50`，与托盘/引擎/UI 的内存预算
分离。

## 内部 HTTP 接口

搜索子进程只监听本机 unix socket（Windows 回退回环 TCP），所有接口都要求
`Authorization: Bearer <token>`，token 由托盘随机生成并经环境变量传入，使用
常量时间比较，缺失或错误返回 401；请求体上限默认 1 MiB，插件导入接口放宽到 8 MiB
（容纳 4 MiB zip 的 base64 编码）。

| 方法与路径 | 请求 / 响应 | 说明 |
| --- | --- | --- |
| `POST /internal/search` | `{query, category, page, page_size}` → `{results: [...]}` | 聚合本地索引与插件；`page` 从 1 开始，`page_size` 超过 `max_results` 会被截断 |
| `GET /internal/stats` | 见下文统计结构 | 爬虫/scrape/馈源/索引/插件/搜索调用快照 |
| `GET /internal/healthz` | `{"ok":true}` | 健康检查 |
| `GET /internal/plugins` | → `{"plugins":[...]}` | 返回插件目录清单（含停用与错误条目、分类、启用状态） |
| `POST /internal/plugins/reload` | → `{"ok":true,"plugins":[...]}` | 清空插件编译缓存并返回完整插件清单 |
| `POST /internal/plugins/enable` | `{file, enabled}` → `{"plugins":[...]}` | 启用或停用指定插件，返回最新清单 |
| `POST /internal/plugins/delete` | `{file}` → `{"plugins":[...]}` | 删除指定插件文件，返回最新清单 |
| `POST /internal/plugins/import` | `{data}`（zip 字节，JSON base64） → `{"imported":[...],"plugins":[...]}` | 校验并导入本地插件 ZIP，返回导入文件名与最新清单 |
| `POST /internal/filter` | `{adult, spam}` → `{"ok":true,"adult":...,"spam":...}` | 热更新入库过滤开关 |

引擎侧 `torrentsearch.DiscoveryClient` 读取 `<config>/search.json` 发现文件，等待
发现文件最多 2 秒、轮询间隔 50ms；搜索请求超时 20 秒，响应体上限 8 MiB，固定返回
每页 200 条；插件管理请求复用同一客户端，`ImportPluginZip` 发送原始 zip 字节；
发现文件或连接不可用时返回「请开启种子搜索」错误。

### 统计结构

`GET /internal/stats` 返回：

- `index`：`count` 与 `counters`（持久化计数器，主要包括 `fetched`、
  `adult_filtered`、`spam_filtered`、`engine_synced`）。
- `crawler`：`enabled`、`seen`、`nodes`、`queued`、`sampled`、`sample_err`、
  `harvested`。
- `scraper`（启用时）：`queue`、`scraped`、`seeded`、`scrape_errs`、`dropped`、
  `evicted`。
- `feeds`（启用时）：`polls`、`items`、`queued`、`aliased`、`errors`、`fetched`、
  `timed_out`。
- `plugins`：`searches`、`errors`、`timeouts`、`loaded`。
- `search`：`requests`、`errors`。
- `engine_sync`：`enabled`、`tasks`（最近一次列表的 BT 任务数）、`runs`、
  `errors`、`exported`、`skipped`、`last_success`、`last_error`。

## 进程启动、停止与重启

- 托管文件与通道参数见 [searchmgr](../internal/searchmgr/README.md)：
  `LETGO_SEARCH_CHILD`、`LETGO_SEARCH_LISTEN`、`LETGO_SEARCH_TOKEN`、
  `LETGO_SEARCH_TRANSPORT`（仅支持 `http`）、`LETGO_SEARCH_FILTER_ADULT`、
  `LETGO_SEARCH_FILTER_SPAM`，以及 `-config <dir>`。
- 子进程等待监听就绪最多 5 秒，启动成功后写入 `<config>/search.json`（权限 0600，
  含地址、token、传输、PID 与配置目录）；退出时删除发现文件与 unix socket。
- 停止方式：关闭 stdin 管道触发 EOF（托盘退出、关闭开关或托盘崩溃自动关管道），
  另外响应 SIGINT/SIGTERM；先停 HTTP，再停爬虫抓取器，最后关闭 SQLite。8 秒内未
  退出则强制终止，再等待 2 秒回收。
- 异常退出且开关仍开启时按 2s / 5s / 10s 退避重启；稳定运行 30 秒后重置退避。

## 运行文件

| 文件 / 目录 | 说明 |
| --- | --- |
| `<config>/search.sqlite` | 本地种子索引与统计计数器；WAL 模式下另有 `-wal` / `-shm` |
| `<config>/search.json` | 搜索子进程发现文件（0600），仅运行期间存在 |
| `<config>/search-config.json` | 可选配置文件；不存在时使用硬件自适应默认值 |
| `<config>/engine.json` | 下载引擎发现文件（0600），引擎运行期间由搜索子进程同步元数据时读取 |
| `<config>/search-plugins/` | Lua 插件目录；首次启动写入内嵌 `apibay.lua` |
| `<cache>/letgo/search-<16hex>.sock` | 托盘与搜索子进程之间的 unix socket（Windows 为回环 TCP） |

## 排障

| 现象 | 排查方向 |
| --- | --- |
| 工具栏没有搜索图标 / `search_torrents` 提示未开启 | 设置 → 实验室开启「BT 种子搜索」；确认搜索子进程已启动、`<config>/search.json` 存在 |
| 搜索无本地结果 | 本地索引只收录爬虫捕获、下载引擎 BT 任务元数据或 RSS 馈源指定且成功获取元数据的种子；RSS 默认无馈源，需要在 `search-config.json` 的 `feeds` 中自行添加；查看 `/internal/stats` 的 `crawler` / `feeds` / `engine_sync` / `index.counters` |
| 下载引擎里的 BT 任务未进入本地索引 | 同步仅在引擎运行且存在 `<config>/engine.json` 时生效，传输协议需为 `http`；磁力任务尚未取得元数据时会保持 `skipped` 并在下轮重试；检查 `/internal/stats` 的 `engine_sync.last_error` 与 `exported` |
| 插件结果缺失 | 在设置 → 实验室的插件管理区确认插件已启用且无加载错误；检查 `<config>/search-plugins/*.lua` 是否解析/编译通过、插件是否返回非法 info_hash、是否超过 `plugin_timeout`；查看日志与 `/internal/stats` 的 `plugins.errors/timeouts` |
| 导入插件 ZIP 失败 | 确认 ZIP ≤ 4 MiB、包含 `.lua` 文件、单文件 ≤ 1 MiB、无重名/符号链接且 Lua 能通过编译；界面与日志会显示具体校验错误 |
| 内置结果被错误过滤 | 实验室折叠子选项中的成人/垃圾过滤默认可能被开启；关闭后仅影响之后入库的记录，已过滤记录需要重新抓取或删除 `search.sqlite` 重建索引 |
| 启动失败提示 config | `search-config.json` JSON 语法或时长格式不合法；修正或删除该文件 |

## 测试

```sh
go test ./internal/search/... ./internal/searchmgr/ ./internal/torrentsearch/
go test ./internal/ui/ -run 'TestSettingsLabTorrentSearch|TestTorrentSearch'
```

- `internal/search/server`：配置默认值/覆盖、资源参数推导、聚合去重排序与分类规则、
  过滤入库与 RSS 别名、下载引擎元数据同步、插件隔离、内部 HTTP 鉴权与热更新。
- `internal/search/filter`：成人/垃圾判定与例外规则。
- `internal/search/feeds`：RSS 解析、重试、别名与响应体上限。
- `internal/search/enginesync`：引擎发现、`list`/`export_torrent` 调取、任务缓存、跳过重试与统计。
- `internal/searchmgr`：子进程生命周期、重启退避、过滤开关同步与依赖边界。
- `internal/torrentsearch`：发现文件读取、请求构造、错误处理。
- 桌面端与 Web 浏览器测试覆盖实验室折叠子选项的显隐、默认折叠与持久化。
