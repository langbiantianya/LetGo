# 开发与构建

## 环境

- Go 版本以根目录 `go.mod` 为准。
- UI 使用纯 Go 的 [mygo](https://github.com/egoist/mygo) 框架，整个项目
  `CGO_ENABLED=0` 即可构建，不需要 C/C++ 工具链。
- BitTorrent 使用纯 Go 的 `github.com/anacrolix/torrent`，同样无 C 依赖。
- 内置种子搜索使用纯 Go 的 `anacrolix/dht`、`anacrolix/torrent`、`modernc.org/sqlite`
  与 `gopher-lua`，同样不引入 C 依赖。

Flatpak、Windows 与 macOS 打包均以 `CGO_ENABLED=0` 按目标架构构建；打包说明见
[Flatpak 安装包](../flatpak/README.md)、[Windows 安装包](../installer/README.md) 与
[macOS 安装包](macos/README.md)。
Linux 的 `.deb` / `.rpm` / Arch `.pkg.tar.zst` 由 `scripts/package_linux.sh`
生成：x86_64、aarch64 与 armv7 使用 Go 交叉编译，龙芯 LoongArch 使用官方 Go
工具链；`scripts/package_loong64.sh` 是龙芯的兼容入口。

## 本机构建

```sh
go build -o bin/letgo.exe .                            # Windows 托盘主进程
go build -o bin/letgo-ui.exe ./cmd/letgo-ui             # Windows 独立 UI
go build -o bin/letgo-engine.exe ./cmd/letgo-engine     # Windows 下载引擎
go build -o bin/letgo-tui.exe ./cmd/letgo-tui           # Windows 独立终端界面
go build -o bin/letgo-search.exe ./cmd/letgo-search     # Windows 种子搜索子进程
go build -o bin/letgo .                                # Linux / macOS 托盘主进程
go build -o bin/letgo-ui ./cmd/letgo-ui                 # Linux / macOS 独立 UI
go build -o bin/letgo-engine ./cmd/letgo-engine         # Linux / macOS 下载引擎
go build -o bin/letgo-tui ./cmd/letgo-tui               # Linux / macOS 独立终端界面
go build -o bin/letgo-search ./cmd/letgo-search         # Linux / macOS 种子搜索子进程
```

托盘主进程按需拉起同目录的 `letgo-ui`、`letgo-engine`（开启搜索时还有 `letgo-search`），`letgo tui` 启动同目录的 `letgo-tui`；缺少任一程序时会明确报错，所以五个二进制都要构建。正式打包始终同时发布这五个程序。

正式安装包由各平台脚本生成，统一写入版本信息并校验目标架构：

```powershell
pwsh -File scripts\package.ps1
```

```sh
./scripts/build_flatpak.sh
```

### Linux 安装包（deb / rpm / Arch）

```sh
./scripts/package_linux.sh --arch x86_64              # amd64 deb + x86_64 rpm + x86_64 Arch
./scripts/package_linux.sh --arch aarch64             # arm64 deb + aarch64 rpm + aarch64 Arch
./scripts/package_linux.sh --arch armv7               # armhf deb + armv7hl rpm + armv7h Arch
./scripts/package_linux.sh --arch loong64 --world old # 旧世界 ABI 1.0，仅 deb + rpm
./scripts/package_linux.sh --arch loong64 --world new # 新世界 ABI 2.0，deb + rpm + loong64 Arch
```

也可继续使用龙芯兼容入口：

```sh
./scripts/package_loong64.sh --world old
./scripts/package_loong64.sh --world new
```

产物写到 `dist/`：

- `.deb`：`letgo-linux-<版本>-<deb架构>.deb`，龙芯额外带 `-abi1.0` / `-abi2.0`
- `.rpm`：`letgo-linux-<版本>-<rpm架构>.rpm`，龙芯额外带 `-abi1.0` / `-abi2.0`
- Arch：`letgo-linux-<版本>-1-<Arch架构>.pkg.tar.zst`，龙芯新世界额外带 `-abi2.0`（旧世界不支持 Arch 包）

`--formats deb,rpm` 可以只生成指定格式。deb 在缺少 `dpkg-deb` 时回退到
`ar` + `tar` + `xz`；rpm 使用 `rpmbuild`；Arch 包内生成标准 `.PKGINFO`、
`.MTREE` 与 `.INSTALL`。龙芯工具链下载并缓存在 `.tools/loong64-go/`，新世界
工具链版本较低，脚本会临时生成 vendor 并下调模块语言版本标注；工具链与
架构对应关系见 [持续集成](../.github/workflows/README.md)。本地已有工具链压缩包
时可用 `--toolchain-tar` 跳过下载；打包依赖 `rpmbuild`、`zstd`、`python3`、
`readelf` 与 `dpkg-deb`（或 `ar`/`tar`/`xz`）。

### macOS 安装包（DMG / ZIP / PKG）

```sh
./scripts/package_macos.sh --arch arm64                 # Apple Silicon DMG（默认）
./scripts/package_macos.sh --arch amd64 --format dmg,zip # Intel DMG + ZIP
./scripts/package_macos.sh --arch universal --format all # universal DMG + ZIP + PKG
```

脚本生成 `LetGo.app` 并把 `letgo`、`letgo-ui`、`letgo-engine`、`letgo-tui`、
`letgo-search` 五个二进制全部放进 `Contents/MacOS/`（保持主进程按可执行文件同目录查找子进程的逻辑不变），
声明 `org.langbiantianya.LetGo`、`letgo://` URL scheme 与 `.torrent` 文档关联。默认使用
ad-hoc 签名；传 `--sign` 与 `--notarize-profile` 可启用 Developer ID 签名与公证。
在 Linux 等非 macOS 主机上可加 `--stage-only` 交叉编译并验证 `.app` 结构。完整说明
见 [macOS 安装包](macos/README.md)。

## 版本元数据

`internal/version` 提供 `Version`、`Commit`、`Date` 三个变量，默认是开发期占位符。
Windows、Linux 与 macOS 打包脚本会通过 `go build -ldflags -X` 注入 `git describe`、
短提交号和 UTC 构建时间。手工构建也可以传入同样的链接参数。

启动时日志会打印版本信息（托盘与引擎都会输出，格式如下）：

```text
letgo-engine <version> (commit <commit>, built <date>)
```

## 测试

快速运行全量测试：

```sh
go test ./...
```

单包或指定用例：

```sh
go test -v ./internal/engine/
go test -v ./internal/scheduler/ -run TestStartIsAsync
```

需要 `-race` 时（依赖本机 C 工具链，`go-utp` 在 cgo 开启时会编译 C++）：

```sh
go test -race \
  ./internal/rpc/... ./internal/appservice/ ./internal/uimgr/... \
  ./internal/enginemgr/... ./internal/api/ ./internal/urlkind/ ./internal/ui/...
```

### 内置种子搜索测试

```sh
go test ./internal/search/... ./internal/searchmgr/ ./internal/torrentsearch/
```

搜索子进程各包（crawler / scraper / metadata / enginesync / feeds / store / filter /
plugin / server）与进程管理、引擎客户端都有独立单元测试；桌面端与远程 Web 的搜索
入口和实验室折叠子选项也有界面测试。细节见 [内置种子搜索引擎](search-engine.md)。

### 各包测试重点

| 范围 | 覆盖内容 |
| --- | --- |
| `internal/protocol` | HTTP/HTTPS/WebDAV 使用 `httptest`；FTP 用内置纯 Go 服务器自动跑 live 用例；代理/PAC 解析 |
| `internal/engine` | 分片规划、Range/单流回退、预取开关、摘要校验、多源换源、前缀保留、ETA、重试熔断 |
| `internal/scheduler` | 异步启动、并发上限/FIFO、优先级/ETA 排序、AIMD、源画像、多源、带宽预算、BT 编排、定时计划与单任务限速 |
| `internal/appservice` | 契约 Handler、设置归一与同步、BT 详情映射、远程内置用户与 OAuth 绑定管理 |
| `internal/rpc` | 契约/OpenAPI 一致性、gRPC 与 HTTP 传输、单协议恢复与重连 |
| `internal/uimgr` / `internal/enginemgr` | UI 会话与引擎子进程生命周期、转发、空闲释放、EOF 退出与重启 |
| `internal/search/...` | 配置默认值与硬件资源推导、聚合去重排序、成人/垃圾过滤、RSS 解析与重试、插件沙箱与隔离、内部 HTTP 鉴权与热更新 |
| `internal/searchmgr` / `internal/torrentsearch` | 搜索子进程生命周期、过滤开关同步、发现文件客户端、内部 HTTP 调用与依赖边界 |
| `cmd/letgo-engine` / `cmd/letgo-ui` / `cmd/letgo-tui` / `cmd/letgo-search` | 进程入口、依赖边界与同目录可执行文件解析 |
| `internal/ui` | mygo 无头 Tester 的交互与渲染、任务详情与设置页 |
| `internal/handoff` | 扩展来源策略、候选端口顺延、回环绑定、请求校验与发现文件 |
| `internal/bittorrent` | 种子解析、元数据缓存、本机做种端到端下载、每任务限速器 |
| `internal/store` / `internal/settings` | 字段迁移与往返、设置默认值/归一/夹取 |
| `internal/postaction` | 下载完成后动作的参数展开与平台执行 |
| `internal/remotehttp` | 内置用户进程内直连 appservice、鉴权与会话、OAuth 绑定、TLS、静态托管与目录逃逸防护 |
| `internal/remoteauth` | 内置用户唯一性、argon2id 哈希、会话滑动续期、登录限速双维度、旧库遗留数据清理 |
| `internal/secretbox` | AES-256-GCM 往返、密钥文件权限、篡改与换密钥拒绝 |

值得优先关注的用例：

- `internal/scheduler.TestStartIsAsync`：不可达端口下 `Start` 500ms 内返回，任务
  最终进入 `Failed`；`TestMaxConcurrent_*` 用 `blockingServer` 精确验证排队与
  promote。
- `internal/enginemgr`：使用测试二进制自身充当 fake engine，覆盖 `Ensure` 调用/
  事件/设置转发、无 UI 且无活动任务时的空闲释放、异常退出后重启。
- `internal/bittorrent.TestDownloadFromLoopbackPeer`：本机做种端下载并验证文件内容、
  `.part` 重命名和真实上传。

需要监听回环端口的测试（BT 端到端、`internal/handoff`、部分 engine 用例）在受限
沙箱中会自动跳过。`internal/engine.TestRealDownload` 依赖外部网络，离线环境可能
超时。

### FTP 测试服务器

协议测试的 live FTP 用例会自动编译并启动 `scripts/ftp_test_server/ftpd.go`，测试
结束自动清理，无需手动运行。手动调试时：

```sh
go run scripts/ftp_test_server/ftpd.go --root /tmp/ftp_test_root

# 可选：Python 版（需先初始化虚拟环境）
./scripts/setup_test_env.sh
/tmp/ftp_pytest_venv/bin/python3 scripts/ftp_server.py --root /tmp/ftp_test_root
```

| 脚本 | 用途 |
| --- | --- |
| `scripts/ftp_test_server/ftpd.go` | 纯 Go FTP 测试服务器，供自动化测试与手动调试 |
| `scripts/ftp_server.py` | Python pyftpdlib 手动调试服务器 |
| `scripts/setup_test_env.sh` | 安装 Python 手动调试环境（自动化测试不依赖它） |

### 浏览器扩展

```sh
cd letgo-extension
npm test
npm run check
```

扩展的构建、测试与排障说明见
[letgo-extension/README.md](../letgo-extension/README.md)。

### 远程 Web 前端

远程前端在 `internal/webassets/dist/` 下，是**纯手写**的 HTML + CSS + 原生 JS：
不引框架、不引 CDN、不依赖构建步骤。资源在**构建期**通过 `go:embed` 打进二进制，
运行期不读文件系统。

改动前端后重新构建二进制即可生效（`go build ./...` 会重新嵌入资源）。语言包是
**唯一一份**手写源 `locales/<lang>.json`：桌面端由 mygo catalog 读取，Web 端由
`i18n.js` 请求 `/locales/<lang>.json`，服务端从同一份内嵌语言包返回。六种语言的
key 集合必须保持一致——缺一种语言会静默回落到源语言，测试里很难发现。

前端与桌面端是同一个应用的两种皮肤，配色与尺寸直接取 mygo 主题值，不另起一套。
详见 [internal/webassets/README.md](../internal/webassets/README.md)。

### 远程服务

远程 HTTP 服务跑在引擎进程内，契约新增方法时零改动自动透传。改动契约后需要同步
四处：`internal/api/methods.go`（方法表）、`proto/letgo/v1/letgo.proto`（gRPC 权威源，
用 `scripts/gen_proto.sh` 重新生成）、`internal/rpc/grpcx` 的字段转换，以及
`internal/rpc/httpx/openapi.yaml`。一致性由 `internal/rpc` 的契约测试保障。

远程服务相关的测试基线：

```sh
go test -count=1 ./internal/remotehttp/ ./internal/remoteauth/ ./internal/secretbox/
go test -race -count=1 ./internal/remotehttp/ ./internal/remoteauth/ ./internal/appservice/
```

详见 [internal/remotehttp](../internal/remotehttp/README.md)。

## 代码入口

托盘主进程、UI 子进程、下载引擎子进程、种子搜索子进程和浏览器接力的整体关系见
[架构说明](architecture.md)。种子搜索的流水线、配置与插件开发说明见
[内置种子搜索引擎](search-engine.md)。各模块职责见根 README 的文档索引。
