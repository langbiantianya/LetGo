# macOS 安装包构建

LetGo 的 macOS 打包脚本是 `scripts/package_macos.sh`，生成标准 `.app` 应用包以及
DMG、ZIP、PKG 三种安装/分发格式。五个二进制均为纯 Go（`CGO_ENABLED=0`），不需要
C/C++ 工具链；签名、图标封装、DMG/ZIP/PKG 制作全部使用 macOS 自带工具，不依赖
第三方打包工具。

## 运行要求与产物

- 最低系统版本：**macOS 13.0**（与 mygo 默认最低版本一致）。
- Bundle ID：`org.langbiantianya.LetGo`（与 Linux Flatpak/桌面项的应用 ID 一致）。
- 支持架构：`arm64`（Apple Silicon）、`amd64`（Intel）、`universal`（lipo 胖二进制，
  一个包同时支持两种架构）。

产物默认输出到 `dist/`（`<版本>` 取 `git describe` 提取出的数字版本，如 `1.2.0`）：

| 格式 | 文件名 | 说明 |
| --- | --- | --- |
| DMG | `letgo-macos-<版本>-<arch>.dmg` | 带 `/Applications` 快捷方式的压缩只读磁盘映像，拖入「应用程序」即完成安装（默认） |
| ZIP | `letgo-macos-<版本>-<arch>.zip` | `ditto --sequesterRsrc --keepParent` 封装的 `.app` 压缩包，保留签名与权限 |
| PKG | `letgo-macos-<版本>-<arch>.pkg` | `pkgbuild` 生成的安装器包，安装位置固定为 `/Applications` |

## 应用包结构

```
LetGo.app/Contents/
├── Info.plist                  # Bundle ID、版本、letgo:// URL scheme、.torrent 文档关联
├── PkgInfo
├── MacOS/
│   ├── letgo                    # 托盘主进程（CFBundleExecutable）
│   ├── letgo-ui                 # 独立 UI 子进程
│   ├── letgo-engine             # 独立下载引擎子进程（兼 config 子命令后端）
│   ├── letgo-tui                # 独立终端界面子进程
│   └── letgo-search             # 独立种子搜索子进程（按实验室开关拉起）
└── Resources/
    └── AppIcon.icns            # 由 assets/icon-1024.png 生成
```

五个可执行文件必须放在同一个 `Contents/MacOS/` 目录下：托盘主进程通过
`filepath.Dir(os.Executable())` 查找同目录的 `letgo-ui`、`letgo-engine`、
`letgo-tui` 与 `letgo-search`（见 `internal/uimgr`、`internal/enginemgr`、
`internal/searchmgr` 与 `main.go`），这样放
不需要改动进程查找逻辑，也能被 `codesign` 一并签名封入 bundle。

macOS 的 `letgo://` 深链与双击 `.torrent` 文件走 LaunchServices 的 AppleEvent
（`application:openURLs:` / `application:openFiles:`），而不是命令行 `argv`。脚本在
编译时注入 `-X github.com/egoist/mygo.packageURLSchemes=letgo`，主程序在 `darwin`
下注册了 `mygo.App.OnOpenURL` 与 `mygo.App.OnOpenFiles` 回调接到统一的
`handleDownloadURL` 入口，并对启动参数做一次去重；开机自启（`SMAppService`）同样
依赖完整的 `.app` 包结构，从 `LetGo.app` 运行即可正常生效。

## 本地构建

必须在 **macOS** 主机上运行完整打包（需要 `codesign`、`hdiutil`、`ditto`、
`iconutil`/`sips`、`pkgbuild`、`lipo` 与 `python3`；这些均为 macOS 系统自带，安装
Xcode Command Line Tools 后齐备）：

```sh
# 默认按宿主架构出 DMG
./scripts/package_macos.sh

# 指定架构与格式
./scripts/package_macos.sh --arch arm64 --format dmg,zip
./scripts/package_macos.sh --arch amd64
./scripts/package_macos.sh --arch universal --format all   # universal DMG + ZIP + PKG

# 常用选项
./scripts/package_macos.sh --version v1.2.0 --output-dir out/macos
./scripts/package_macos.sh --skip-build --arch arm64        # 复用 dist/.macos-build 中已编好的二进制
./scripts/package_macos.sh --help
```

在非 macOS 机器（如 Linux）上可以加 `--stage-only` 交叉编译并验证 `.app` 目录结构、
`Info.plist` 与 `AppIcon.icns`（不签名、不生成 DMG/ZIP/PKG）：

```sh
./scripts/package_macos.sh --arch arm64 --stage-only --output-dir /tmp/macos-stage
```

## 代码签名与公证

- **默认 ad-hoc 签名**（`--sign -`）：对每个子进程二进制和外层 `.app` 单独执行
  `codesign --force --sign -` 并做 `codesign --verify --deep --strict` 校验。打包出的
  应用在本地可正常运行，但在其他 Mac 上首次打开会被 Gatekeeper 拦截（未公证）：
  在 Finder 中**右键 → 打开**确认即可放行。
- **Developer ID 签名**（对外分发推荐）：

  ```sh
  ./scripts/package_macos.sh --arch universal --format dmg \
    --sign "Developer ID Application: Your Name (TEAMID)"
  ```

  非 ad-hoc 身份会自动追加 `--options runtime --timestamp`（Hardened Runtime），
  并对 DMG 一并签名。也可以设置环境变量 `MACOS_SIGNING_IDENTITY`。
- **公证（Notarization）**：先用 keychain profile 存好 `notarytool` 凭证，再传
  `--notarize-profile`（或 `MACOS_NOTARIZE_PROFILE`）；脚本会在生成 DMG 后执行
  `xcrun notarytool submit ... --wait` 和 `xcrun stapler staple`。公证要求非 ad-hoc
  签名且 `--format` 包含 `dmg`：

  ```sh
  xcrun notarytool store-credentials LetGo \
    --apple-id "you@example.com" --team-id TEAMID --password "app-specific-password"

  ./scripts/package_macos.sh --arch universal \
    --sign "Developer ID Application: Your Name (TEAMID)" \
    --notarize-profile LetGo
  ```

- **PKG 安装器签名**：`--sign` 签的是应用代码；若需要给 `.pkg` 本身签名，传入
  `--installer-sign "Developer ID Installer: Your Name (TEAMID)"`（或环境变量
  `MACOS_INSTALLER_SIGN_IDENTITY`）。

## 安装与使用提示

1. 打开 DMG，把 `LetGo.app` 拖到 `/Applications`（或 PKG 直接安装到 `/Applications`）。
2. 从 `/Applications` 中启动 LetGo，而不是长期直接在 DMG 挂载卷里运行——macOS 对
   从可移动镜像直接运行的应用会启用 App Translocation，可能影响 `letgo://` 默认
   处理器注册和开机自启。
3. `letgo://` 协议与 `.torrent` 关联由 `Info.plist` 声明，首次从 `.app` 启动后由
   LaunchServices 注册；也可在浏览器扩展里走本地端口通道（默认优先），无需协议关联。

## CI 构建与发布

`.github/workflows/macos.yml` 与 `windows.yml` 结构对齐：

| job | runner | 命令 | artifact |
| --- | --- | --- | --- |
| `macos-arm64` | `macos-15-intel`（交叉编译 arm64） | `./scripts/package_macos.sh --arch arm64 --format all` | `letgo-macos-arm64`（DMG/ZIP/PKG） |
| `macos-amd64` | `macos-15-intel`（原生 Intel） | `./scripts/package_macos.sh --arch amd64 --format all` | `letgo-macos-amd64`（DMG/ZIP/PKG） |

- 触发条件：push 到 `master`、推送 `v*` tag、PR 到 `master`、手动 `workflow_dispatch`。
- 产物保留 30 天；推送 `v*` tag 时 `release` job 把两个架构的全部 DMG/ZIP/PKG 发布到
  GitHub Release。
- CI 默认使用 ad-hoc 签名以保证构建链路稳定。如需改为 Developer ID 签名 + 公证，
  可在 runner 上用 `security create-keychain` / `security import` 导入证书后给
  `package_macos.sh` 传 `--sign` 与 `--notarize-profile`（或对应环境变量）。
