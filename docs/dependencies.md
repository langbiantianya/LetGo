# 第三方依赖与许可协议

LetGo 本体采用 [Mozilla Public License 2.0](../LICENSE)（MPL 2.0）。本文列出项目直接使用的第三方开源组件与内嵌资源、各自的用途、开源协议及官网/代码仓库地址；完整 Go 模块（含间接依赖）及精确版本以 [go.mod](../go.mod) 为准。

## 界面与终端

| 组件 | 用途 | 开源协议 | 官网/仓库 |
| --- | --- | --- | --- |
| MyGo | 原生桌面界面、窗口、托盘与事件框架 | MIT | https://github.com/egoist/mygo |
| Bubble Tea | 终端界面（TUI）运行时与事件循环 | MIT | https://github.com/charmbracelet/bubbletea |
| Bubbles | 终端界面组件（列表、输入、进度等） | MIT | https://github.com/charmbracelet/bubbles |
| Lip Gloss | 终端界面布局与样式 | MIT | https://github.com/charmbracelet/lipgloss |
| charmbracelet/x/ansi | ANSI 转义序列解析与终端输出处理 | MIT | https://github.com/charmbracelet/x/tree/main/ansi |

## 下载与网络

| 组件 | 用途 | 开源协议 | 官网/仓库 |
| --- | --- | --- | --- |
| anacrolix/torrent | BitTorrent 协议栈（种子/磁力解析、DHT、PEX、uTP、UPnP/NAT-PMP、做种等），同时用于搜索子进程的 BEP 9 元数据抓取与 announce 解析 | MPL-2.0 | https://github.com/anacrolix/torrent |
| anacrolix/dht | DHT 节点与 BEP 51 采样，驱动内置种子爬虫 | MPL-2.0 | https://github.com/anacrolix/dht |
| jlaffaye/ftp | FTP 协议客户端 | ISC | https://github.com/jlaffaye/ftp |
| Goja | 纯 Go JavaScript 引擎，执行代理自动配置（PAC）脚本 | MIT | https://github.com/dop251/goja |
| gopher-lua | 纯 Go Lua 虚拟机，运行内置种子搜索的 Lua 站点插件 | MIT | https://github.com/yuin/gopher-lua |
| golang.org/x/crypto | 密码学实现（远程登录口令的 argon2id 哈希等） | BSD-3-Clause | https://cs.opensource.google/go/x/crypto |
| golang.org/x/net | HTTP 代理规则解析、HTTP 头校验与代理拨号支持 | BSD-3-Clause | https://cs.opensource.google/go/x/net |
| golang.org/x/sys | 平台系统调用封装（Linux 磁盘预分配、Windows 注册表系统代理、URL 启动、下载目录等） | BSD-3-Clause | https://cs.opensource.google/go/x/sys |
| golang.org/x/time | 令牌桶限速（分片下载与带宽调度） | BSD-3-Clause | https://cs.opensource.google/go/x/time |

## 存储与通信

| 组件 | 用途 | 开源协议 | 官网/仓库 |
| --- | --- | --- | --- |
| modernc.org/sqlite | 纯 Go SQLite 驱动（任务存储、远程认证数据库与搜索子进程的本地种子索引） | BSD-3-Clause | https://gitlab.com/cznic/sqlite |
| gRPC | 托盘主进程、UI 子进程、下载引擎与远程服务之间的 RPC 通信 | Apache-2.0 | https://github.com/grpc/grpc-go |
| Protobuf | RPC 契约消息定义与序列化 | BSD-3-Clause | https://github.com/protocolbuffers/protobuf-go |
| YAML v3 | OpenAPI 规范 YAML 解析（构建期生成 openapi.json 与测试校验） | Apache-2.0 / MIT | https://github.com/yaml/go-yaml |

## 字体与图标

| 组件 | 用途 | 开源协议 | 官网/仓库 |
| --- | --- | --- | --- |
| LXGW Marker Gothic · 霞鹜漫黑 | 「手账」主题内嵌手写字体（版权声明与协议全文见 [LXGWMarkerGothic-OFL.txt](../internal/ui/assets/fonts/LXGWMarkerGothic-OFL.txt)） | OFL-1.1 | https://github.com/lxgw/LxgwMarkerGothic |
| Lucide Icons | 桌面端默认主题与远程 Web 界面图标（内嵌 SVG，取自 lucide-static v1.89.0；手账主题的手绘图标为项目原创） | ISC | https://github.com/lucide-icons/lucide |

## 许可说明

- 项目代码按 MPL-2.0 授权，各第三方组件仍遵循其自身的开源协议，互不影响。
- 重新分发程序或安装包时，需保留对应组件的版权声明与协议文本；内嵌的霞鹜漫黑字体按 OFL-1.1 要求，其版权声明与协议全文随源码及各平台安装包一并分发（`/usr/share/doc/letgo/`、Windows 安装目录、macOS 应用资源目录、Flatpak `/app/share/licenses/org.langbiantianya.LetGo/` 及落地页 [LXGWMarkerGothic-OFL.txt](../site/public/licenses/LXGWMarkerGothic-OFL.txt)）。
- OFL-1.1 仅约束字体文件本身：不得单独出售字体，修改字体时不得使用保留名称「LXGW」「霞鹜」，衍生字体须继续按 OFL 授权。
