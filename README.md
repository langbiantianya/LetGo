# LetGo

欢迎使用 LetGo！如果遇到问题、有功能建议，或者发现文档与打包遗漏，
欢迎到 [GitHub Issues](https://github.com/langbiantianya/letgo/issues)
提交 issue。

用 Go 从零实现的跨平台下载管理器：原生 mygo 桌面界面、SQLite 状态持久化、并发分片
下载、BitTorrent、内置种子搜索引擎、浏览器接力，以及一个可选的远程 HTTP 服务
（自带 Web 前端，可在手机或另一台电脑上管理任务）。

整个项目是**纯 Go**（`CGO_ENABLED=0` 即可构建），不依赖 Electron、不依赖 Qt、不需要
C/C++ 工具链。UI 用 [mygo](https://github.com/egoist/mygo) 原生控件，BitTorrent 用
纯 Go 的 [anacrolix/torrent](https://github.com/anacrolix/torrent)。

![Windows 10 22H2 虚拟机](docs/截图/420a5609b4dc4a3fd695629986a62e7e.png)

## 系统与 CPU 架构支持

| 系统 | CPU 架构 | 支持情况 |
| --- | --- | --- |
| Windows | x86_64（amd64） | MSI / EXE 安装包 |
| Windows | ARM64 | MSI / EXE 安装包 |
| Linux | x86_64（amd64） | Flatpak、`.deb`、`.rpm`、Arch `.pkg.tar.zst` |
| Linux | ARM64（aarch64） | Flatpak、`.deb`、`.rpm`、Arch `.pkg.tar.zst` |
| Linux | ARMv7（32 位，`armhf` / `armv7hl` / `armv7h`） | `.deb`、`.rpm`、Arch `.pkg.tar.zst` |
| Linux | LoongArch 旧世界（ABI 1.0，`loong64`） | `.deb`、`.rpm` |
| Linux | LoongArch 新世界（ABI 2.0，`loong64`） | `.deb`、`.rpm`、Arch `.pkg.tar.zst` |
| macOS | Apple Silicon（arm64） | DMG、ZIP、PKG 安装包 |
| macOS | Intel（x86_64，`amd64`） | DMG、ZIP、PKG 安装包 |

- Arch Linux LoongArch 属于新世界 ABI 2.0，因此旧世界不提供 Arch 包。

## 为什么这么设计

**用原生 UI 换取低内存占用。** 内存这么贵，不如来试试看——托盘常驻时只保留托盘
运行时与一条 UI 通道，下载引擎在没有 UI 会话、也没有活动任务时会主动退出。Linux
上的内存占用相比 Electron 类方案通常低一个数量级。

**拆成多个独立进程，各自只该知道自己该知道的事。**

| 进程 | 职责 | 何时存在 |
| --- | --- | --- |
| `letgo` | 托盘、单实例锁、`letgo://` 转发、浏览器接力、UI 与引擎的进程管理 | 常驻 |
| `letgo-ui` | mygo 原生窗口、设置、任务详情 | 有界面时 |
| `letgo-engine` | SQLite、调度器、下载引擎、协议、BitTorrent | 有任务或远程服务时 |
| `letgo-tui` | 终端界面（任务管理与设置），独立编译 | 手动运行 `letgo tui` 或直接启动时 |
| `letgo-search` | 内置 DHT/RSS 种子索引、元数据抓取、Lua 插件聚合 | 开启种子搜索时 |

UI 与引擎都通过 RPC 与托盘通信，托盘不直接链接 store / scheduler / 协议 / BitTorrent，
因此释放引擎后常驻内存里只剩托盘本身。`letgo-tui` 是独立的终端界面二进制，由
`letgo tui` 按同目录查找启动，直接通过发现文件连接引擎 RPC；引擎未启动时会拉起同目录
完整 `letgo` 主程序（已有主实例时通过单实例通道请求其启动引擎），退出 TUI 后主程序
继续运行；找不到完整程序或启动失败才回退离线 SQLite。

**契约先行。** 所有跨进程调用都走 `internal/api` 定义的方法契约，`internal/rpc`
提供 gRPC 与 net/http 两种传输；契约新增方法时，桌面端、远程 API 与 Web 前端
自动同步，不需要在多处重复实现。

## 主要能力

### 下载

- HTTP、HTTPS、FTP、WebDAV 并发下载、断点续传、Range 分片与完整性校验。
- 单任务上下行限速、全局限速开关、优先级加权分配与时段限速表。
- AIMD 自适应并发、智能重试与按 host 熔断、多镜像源故障转移。
- 任务分组、单次定时开始/暂停、任务编辑、导入导出备份。

### BitTorrent

- 磁力链接与 `.torrent` 文件下载、做种、DHT / PEX、分享率与做种时长上限。
- 任务级 tracker 编辑、选择性下载文件、顺序下载、导出 `.torrent`。
- 主工具栏多选本地 `.torrent`、新建任务选择或拖入、系统文件关联打开；普通 HTTP
  响应实际为 `.torrent` 时自动转成 BT 任务。

### 种子搜索

- 实验室可选开启内置 DHT/RSS 种子搜索引擎，独立子进程常驻爬虫建档，不占托盘内存；
  RSS 默认不带任何馈源，由用户按需自行添加；下载引擎运行期间会自动同步 BT 任务的
  种子元数据到本地索引。
- 支持 Lua 插件聚合外部站点（内嵌 apibay 插件示例），结果按做种数/时间去重排序，
  可一键用磁力链接新建任务；桌面端与远程 Web 实验室页可管理插件（启停、删除、重载）
  并导入本地 ZIP 插件包。
- 实验室折叠子选项提供成人/垃圾内容入库过滤，默认关闭，只影响内置索引新入库记录。

### 集成与系统

- 浏览器扩展本地端口接力，以及 `letgo://` URL 协议（含冷启动与单实例转发）。
- 命令行配置：`letgo config list/get/set/keys/reset/export/import` 覆盖设置页全部配置项，
  无需 GUI 即可查看和修改；引擎运行时通过发现文件 + RPC 实时生效，未运行时离线写入
  SQLite。独立编译的 `letgo-tui`（`letgo tui`）提供基于 Bubble Tea 的全屏终端界面，
  引擎未启动时会自动拉起同目录完整的 `letgo` 主程序（已有主实例时请求其拉起引擎），
  退出 TUI 后主程序与引擎继续运行；可实时管理任务（添加、编辑、暂停/继续、
  优先级、删除、重新下载、导出种子）并编辑全部设置（见[使用指南](docs/usage.md)）。
- 系统、手动和 PAC/WPAD 代理。
- 远程 HTTP 服务：可选只开 API，或 API + 内嵌 Web 前端；支持 TLS 终止、
  唯一内置用户 + OIDC OAuth 登录、登录限速、反代信任。
- Windows MSI/EXE、macOS DMG/ZIP/PKG、Linux Flatpak；x86_64/aarch64/armv7 的
  `.deb` / `.rpm` / Arch 包，以及龙芯 LoongArch（旧世界/新世界）的 `.deb` / `.rpm` /
  Arch 包；浏览器扩展支持 Chrome / Firefox。
- 六种语言界面（zh-Hans / zh-Hant / en / ja / de / ru）、托盘常驻与托盘快捷菜单、
  开机自启、剪贴板监视、下载完成后动作。
- 工具栏批量操作、右键菜单与快捷键、详情面板（分块热力图 / BT 节点与分片视图）。

## 快速开始

本地构建只需 Go 工具链（版本见 [开发与构建](docs/development.md)）：

```sh
go build -o bin/letgo .
go build -o bin/letgo-ui ./cmd/letgo-ui
go build -o bin/letgo-engine ./cmd/letgo-engine
go build -o bin/letgo-tui ./cmd/letgo-tui
go build -o bin/letgo-search ./cmd/letgo-search
./bin/letgo
```

`letgo` 是托盘主进程，会按需拉起同目录的 `letgo-ui`、`letgo-engine` 与 `letgo-search`，`letgo tui`
会启动同目录的 `letgo-tui`；五个二进制都需构建，对应程序缺失时会明确报错。

无界面运行（托盘与下载引擎后台运行，不启动 UI 窗口）：

```sh
./bin/letgo -no-gui
```

## 文档目录

### 项目文档

| 文档 | 内容 |
| --- | --- |
| [使用指南](docs/usage.md) | 启动方式、命令行参数、界面功能、种子搜索、远程服务、运行时目录 |
| [内置种子搜索引擎](docs/search-engine.md) | 搜索子进程与通信、DHT/RSS 流水线、Lua 插件、入库过滤、配置文件与排障 |
| [整体架构](docs/architecture.md) | 系统架构图、进程模型、分层、模块职责与数据流 |
| [开发与构建](docs/development.md) | 本地构建、版本元数据、全量与分模块测试、FTP 测试服务器 |

### 打包与发布

| 文档 | 内容 |
| --- | --- |
| [Windows 安装包](installer/README.md) | MSI/EXE 构建、环境要求、安装与排错 |
| [Flatpak 安装包](flatpak/README.md) | 多架构打包、沙箱行为与排错 |
| [macOS 安装包](docs/macos/README.md) | DMG/ZIP/PKG 构建、签名与公证、CI 发布 |
| [持续集成](.github/workflows/README.md) | 代码检查、Windows/Flatpak/Linux 安装包/扩展的 CI job 与发布流程 |
| [浏览器扩展](letgo-extension/README.md) | Chrome / Firefox MV3 扩展的构建、打包与交接协议 |

### 模块文档

| 模块 | 文档 |
| --- | --- |
| 契约层（DTO 与方法表） | [internal/api](internal/api/README.md) |
| 业务应用服务 | [internal/appservice](internal/appservice/README.md) |
| 进程间 RPC | [internal/rpc](internal/rpc/README.md) |
| UI 子进程 | [internal/ui](internal/ui/README.md) |
| UI 会话管理 | [internal/uimgr](internal/uimgr/README.md) |
| 引擎生命周期管理 | [internal/enginemgr](internal/enginemgr/README.md) |
| 托盘 | [internal/tray](internal/tray/README.md) |
| 下载引擎 | [internal/engine](internal/engine/README.md) |
| 下载协议与代理 | [internal/protocol](internal/protocol/README.md) |
| BitTorrent | [internal/bittorrent](internal/bittorrent/README.md) |
| 内置种子搜索实现 | [internal/search](internal/search/README.md) |
| 搜索子进程管理 | [internal/searchmgr](internal/searchmgr/README.md) |
| 引擎侧搜索客户端 | [internal/torrentsearch](internal/torrentsearch/README.md) |
| 自适应策略与带宽预算 | [internal/adaptive](internal/adaptive/README.md) |
| 任务调度 | [internal/scheduler](internal/scheduler/README.md) |
| 任务存储与状态 | [internal/store](internal/store/README.md) |
| 设置 | [internal/settings](internal/settings/README.md) |
| 远程 HTTP 服务 | [internal/remotehttp](internal/remotehttp/README.md) |
| 远程认证库 | [internal/remoteauth](internal/remoteauth/README.md) |
| 密钥静态加密 | [internal/secretbox](internal/secretbox/README.md) |
| 远程 Web 前端 | [internal/webassets](internal/webassets/README.md) |
| 浏览器端口接力 | [internal/handoff](internal/handoff/README.md) |
| URL 协议 | [internal/urllauncher](internal/urllauncher/README.md) |
| URL 分类工具 | [internal/urlkind](internal/urlkind/README.md) |
| 下载完成后动作 | [internal/postaction](internal/postaction/README.md) |
| 全局限速开关 | [internal/limitswitch](internal/limitswitch/README.md) |
| 磁盘容量统计 | [internal/diskstat](internal/diskstat/README.md) |
| 默认下载目录 | [internal/downloaddir](internal/downloaddir/README.md) |
| 磁盘预分配 | [internal/prealloc](internal/prealloc/README.md) |
| 日志 | [internal/logging](internal/logging/README.md) |
| 版本信息 | [internal/version](internal/version/README.md) |

## 许可证

本项目采用 [Mozilla Public License 2.0](LICENSE)（MPL 2.0）。

第三方依赖、内嵌资源、各自的开源协议与用途见 [第三方依赖与许可协议](docs/dependencies.md)。
