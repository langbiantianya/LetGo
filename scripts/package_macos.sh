#!/usr/bin/env bash
# LetGo macOS 安装包构建脚本。
#
# 输出：
#   - LetGo.app：标准 macOS 应用包。主程序 letgo 与 letgo-ui / letgo-engine /
#     letgo-tui / letgo-search 子进程二进制同放在 Contents/MacOS/（uimgr、enginemgr、
#     searchmgr 与 `letgo tui` 都按可执行文件同目录查找它们）。
#   - DMG（默认）：带 /Applications 拖放链接的压缩只读磁盘映像。
#   - ZIP（可选）：保留签名的 .app 压缩包。
#   - PKG（可选）：安装到 /Applications 的 component installer 包。
#
# 五个二进制均为纯 Go（CGO_ENABLED=0），所以 arm64 / amd64 / universal
# 都可以在 macOS runner 上直接交叉编译后用 lipo 合并，无需 C 工具链。
# 签名、DMG、ZIP、PKG 制作依赖 macOS 自带工具（codesign / hdiutil / ditto /
# iconutil / pkgbuild / lipo），不依赖第三方打包工具。
#
# 示例：
#   ./scripts/package_macos.sh --arch arm64
#   ./scripts/package_macos.sh --arch universal --format dmg,zip
#   MACOS_SIGNING_IDENTITY="Developer ID Application: ..." \
#     ./scripts/package_macos.sh --arch universal --notarize-profile LetGo
#   # 在非 macOS 主机上只验证交叉编译与 .app 目录结构：
#   ./scripts/package_macos.sh --arch arm64 --stage-only

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PLIST_TEMPLATE="$REPO_ROOT/installer/macos/Info.plist"
ICON_PNG="$REPO_ROOT/assets/icon-1024.png"

APP_NAME="LetGo"
BUNDLE_ID="org.langbiantianya.LetGo"
MIN_SYSTEM_VERSION="13.0"

ARCH=""
FORMATS="dmg"
VERSION_OVERRIDE=""
OUTPUT_DIR="$REPO_ROOT/dist"
SIGN_IDENTITY="${MACOS_SIGNING_IDENTITY:--}"
NOTARIZE_PROFILE="${MACOS_NOTARIZE_PROFILE:-}"
INSTALLER_SIGN_IDENTITY="${MACOS_INSTALLER_SIGN_IDENTITY:-}"
STAGE_ONLY=0
SKIP_BUILD=0

usage() {
    cat <<EOF
用法: $0 [选项]

  --arch <arch>             arm64 | amd64 | universal（默认宿主架构，x86_64 映射 amd64）
  --format <list>           dmg,zip,pkg 任意逗号组合，或 all（默认 dmg）
  --version <version>       覆盖 git describe 得到的版本号
  --output-dir <dir>        产物目录（默认 <repo>/dist）
  --sign <identity>         签名身份："-" ad-hoc（默认），或 Developer ID Application: ...
  --notarize-profile <名>   用 notarytool keychain profile 公证并 staple（需非 ad-hoc 签名）
  --installer-sign <身份>   PKG 安装器签名身份（可选，默认 PKG 不签名）
  --stage-only              只生成 .app 目录、Info.plist 与 AppIcon.icns，不签名/不压安装包
                            （可在 Linux 交叉编译验证 bundle 结构与纯 Go 编译）
  --skip-build              跳过 go build，复用构建缓存目录中的二进制
  -h, --help                显示帮助

环境变量：MACOS_SIGNING_IDENTITY、MACOS_NOTARIZE_PROFILE、MACOS_INSTALLER_SIGN_IDENTITY
EOF
}

log_step() { printf '\n==> %s\n' "$*"; }
log_info() { printf '    %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

while [[ $# -gt 0 ]]; do
    case "$1" in
        --arch)
            [[ $# -ge 2 ]] || die "--arch 缺少参数"
            ARCH="$2"; shift 2 ;;
        --arch=*) ARCH="${1#*=}"; shift ;;
        --format)
            [[ $# -ge 2 ]] || die "--format 缺少参数"
            FORMATS="$2"; shift 2 ;;
        --format=*) FORMATS="${1#*=}"; shift ;;
        --version)
            [[ $# -ge 2 ]] || die "--version 缺少参数"
            VERSION_OVERRIDE="$2"; shift 2 ;;
        --version=*) VERSION_OVERRIDE="${1#*=}"; shift ;;
        --output-dir)
            [[ $# -ge 2 ]] || die "--output-dir 缺少参数"
            OUTPUT_DIR="$2"; shift 2 ;;
        --output-dir=*) OUTPUT_DIR="${1#*=}"; shift ;;
        --sign)
            [[ $# -ge 2 ]] || die "--sign 缺少参数"
            SIGN_IDENTITY="$2"; shift 2 ;;
        --sign=*) SIGN_IDENTITY="${1#*=}"; shift ;;
        --notarize-profile)
            [[ $# -ge 2 ]] || die "--notarize-profile 缺少参数"
            NOTARIZE_PROFILE="$2"; shift 2 ;;
        --notarize-profile=*) NOTARIZE_PROFILE="${1#*=}"; shift ;;
        --installer-sign)
            [[ $# -ge 2 ]] || die "--installer-sign 缺少参数"
            INSTALLER_SIGN_IDENTITY="$2"; shift 2 ;;
        --installer-sign=*) INSTALLER_SIGN_IDENTITY="${1#*=}"; shift ;;
        --stage-only) STAGE_ONLY=1; shift ;;
        --skip-build) SKIP_BUILD=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) die "未知参数: $1（用 --help 查看帮助）" ;;
    esac
done

# ---------------------------------------------------------------------------
# 参数与宿主环境预检
# ---------------------------------------------------------------------------

if [[ -z "$ARCH" ]]; then
    case "$(uname -m)" in
        arm64|aarch64) ARCH="arm64" ;;
        x86_64|amd64)  ARCH="amd64" ;;
        *) die "无法识别宿主 CPU 架构: $(uname -m)，请显式传 --arch" ;;
    esac
fi
case "$ARCH" in
    arm64|aarch64) ARCH="arm64" ;;
    amd64|x86_64)  ARCH="amd64" ;;
    universal)     ARCH="universal" ;;
    *) die "不支持的 --arch: $ARCH（可选 arm64 / amd64 / universal）" ;;
esac

HOST_OS="$(uname -s)"
if [[ "$HOST_OS" != "Darwin" ]]; then
    if [[ "$STAGE_ONLY" != "1" ]]; then
        die "签名与 DMG/ZIP/PKG 打包必须在 macOS 上运行；非 macOS 主机可加 --stage-only 验证编译与 .app 结构"
    fi
    if [[ "$ARCH" == "universal" && "$STAGE_ONLY" == "1" ]]; then
        # 非 macOS 没有 lipo；universal stage-only 只允许已有缓存切片或跳过合并。
        command -v lipo >/dev/null 2>&1 || die "非 macOS 环境不支持 --arch universal（缺少 lipo）"
    fi
fi

if [[ "$FORMATS" == "all" ]]; then
    FORMATS="dmg,zip,pkg"
fi
WANT_DMG=0; WANT_ZIP=0; WANT_PKG=0
IFS=',' read -r -a FMT_LIST <<< "$FORMATS"
for f in "${FMT_LIST[@]}"; do
    f="$(echo "$f" | tr '[:upper:]' '[:lower:]' | tr -d '[:space:]')"
    [[ -n "$f" ]] || continue
    case "$f" in
        dmg) WANT_DMG=1 ;;
        zip) WANT_ZIP=1 ;;
        pkg) WANT_PKG=1 ;;
        *) die "不支持的格式: $f（可选 dmg / zip / pkg / all）" ;;
    esac
done
if [[ "$STAGE_ONLY" == "1" ]]; then
    WANT_DMG=0; WANT_ZIP=0; WANT_PKG=0
fi
if [[ -n "$NOTARIZE_PROFILE" && "$STAGE_ONLY" == "0" ]]; then
    [[ "$SIGN_IDENTITY" != "-" ]] || die "公证需要 Developer ID 签名身份，不能使用 ad-hoc（-sign -）"
    [[ "$WANT_DMG" == "1" ]] || die "公证以 DMG 为载体提交，请在 --format 中包含 dmg"
fi

command -v go >/dev/null 2>&1 || die "未找到 go 工具链"
command -v python3 >/dev/null 2>&1 || die "未找到 python3（用于生成/校验 Info.plist 与 AppIcon.icns）"
[[ -f "$PLIST_TEMPLATE" ]] || die "缺少 Info.plist 模板: $PLIST_TEMPLATE"
[[ -f "$ICON_PNG" ]] || die "缺少应用图标: $ICON_PNG"

# ---------------------------------------------------------------------------
# 版本号与构建元数据
# ---------------------------------------------------------------------------

RAW_VERSION="${VERSION_OVERRIDE:-$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || true)}"
[[ -n "$RAW_VERSION" ]] || RAW_VERSION="0.0.0-dev"
COMMIT="$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
BUILD_DATE_ISO="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

# Info.plist 的 CFBundleShortVersionString / CFBundleVersion 只接受数字与点。
# 从 v1.2.3-5-gabc-dirty 中提取 1.2.3；提取不到则回退 0.0.0。
SHORT_VERSION="$(python3 - "$RAW_VERSION" <<'PY'
import re, sys
s = sys.argv[1].lstrip("vV")
m = re.match(r"^(\d+(?:\.\d+){0,2})", s)
print(m.group(1) if m else "0.0.0")
PY
)"

ARCH_LABEL="$ARCH"
FILE_BASE="letgo-macos-${SHORT_VERSION}-${ARCH_LABEL}"

LDFLAGS="-s -w"
LDFLAGS+=" -X letgo/internal/version.Version=${RAW_VERSION}"
LDFLAGS+=" -X letgo/internal/version.Commit=${COMMIT}"
LDFLAGS+=" -X letgo/internal/version.Date=${BUILD_DATE_ISO}"
LDFLAGS+=" -X github.com/egoist/mygo.production=1"
LDFLAGS+=" -X github.com/egoist/mygo.packageName=${APP_NAME}"
LDFLAGS+=" -X github.com/egoist/mygo.packageVersion=${SHORT_VERSION}"
LDFLAGS+=" -X github.com/egoist/mygo.packageIdentifier=${BUNDLE_ID}"
LDFLAGS+=" -X github.com/egoist/mygo.packageURLSchemes=letgo"

# 与 `mygo build` 正式构建一致关闭下载器自检和 inspector。
GO_TAGS="mygo_nodownload,mygo_noinspector"

mkdir -p "$OUTPUT_DIR"
# 转成绝对路径：后续子 shell 会 cd 到仓库根，相对路径会跑偏。
OUTPUT_DIR="$(cd "$OUTPUT_DIR" && pwd)"
BUILD_ROOT="$OUTPUT_DIR/.macos-build"
APP_STAGE="$(mktemp -d "$OUTPUT_DIR/.macos-stage-XXXXXX")"
trap 'rm -rf "$APP_STAGE"' EXIT

# ---------------------------------------------------------------------------
# 编译五个二进制并放进 Contents/MacOS（与主可执行文件同目录）
# ---------------------------------------------------------------------------

BIN_DIR_NAMES=(letgo letgo-ui letgo-engine letgo-tui letgo-search)
BIN_PKG_PATHS=(. ./cmd/letgo-ui ./cmd/letgo-engine ./cmd/letgo-tui ./cmd/letgo-search)

build_slice() {
    local goarch="$1"
    local out_dir="$BUILD_ROOT/$goarch"
    mkdir -p "$out_dir"
    if [[ "$SKIP_BUILD" == "1" ]]; then
        log_info "跳过 go build，复用 $out_dir"
        return 0
    fi
    log_step "交叉编译 darwin/${goarch}（CGO_ENABLED=0）"
    for i in "${!BIN_DIR_NAMES[@]}"; do
        local name="${BIN_DIR_NAMES[$i]}"
        local pkg="${BIN_PKG_PATHS[$i]}"
        (cd "$REPO_ROOT" && env GOOS=darwin GOARCH="$goarch" CGO_ENABLED=0 \
            go build -buildvcs=false -trimpath -tags "$GO_TAGS" \
            -ldflags "$LDFLAGS" -o "$out_dir/$name" "$pkg")
        chmod 0755 "$out_dir/$name"
    done
}

verify_macho_arch() {
    local file="$1" expect_arch="$2"
    python3 - "$file" "$expect_arch" <<'PY'
import struct, sys
path, expect = sys.argv[1], sys.argv[2]
with open(path, "rb") as f:
    data = f.read(32)
if len(data) < 8:
    raise SystemExit(f"{path}: 文件太小，不是 Mach-O")
magic, cputype = struct.unpack("<II", data[:8])
# MH_MAGIC_64 = 0xfeedfacf；FAT_MAGIC（lipo 胖二进制）按字节序读作 0xcafebabe 的大端。
if magic == 0xfeedfacf:
    got = {0x01000007: "amd64", 0x0100000C: "arm64"}.get(cputype, hex(cputype))
    if got != expect:
        raise SystemExit(f"{path}: Mach-O 架构为 {got}，期望 {expect}")
elif magic == 0xbebafeca or magic == 0xcafebabe:
    if expect != "universal":
        # lipo 输入应是单架构切片
        raise SystemExit(f"{path}: 意外得到胖二进制，期望单架构 {expect}")
else:
    raise SystemExit(f"{path}: 不是 Mach-O 可执行文件 (magic={magic:#x})")
PY
}

if [[ "$ARCH" == "universal" ]]; then
    build_slice arm64
    build_slice amd64
    command -v lipo >/dev/null 2>&1 || die "universal 构建需要 macOS 自带的 lipo 合并二进制"
    FAT_DIR="$BUILD_ROOT/universal"
    mkdir -p "$FAT_DIR"
    log_step "lipo 合并 universal 二进制"
    for name in "${BIN_DIR_NAMES[@]}"; do
        lipo -create "$BUILD_ROOT/arm64/$name" "$BUILD_ROOT/amd64/$name" -output "$FAT_DIR/$name"
        lipo "$FAT_DIR/$name" -verify_arch arm64 x86_64 || die "$name 缺少 universal 切片"
    done
else
    build_slice "$ARCH"
    for name in "${BIN_DIR_NAMES[@]}"; do
        verify_macho_arch "$BUILD_ROOT/$ARCH/$name" "$ARCH"
    done
fi

SLICE_DIR="$BUILD_ROOT/$ARCH"

log_step "组装 ${APP_NAME}.app"
APP_DIR="$APP_STAGE/${APP_NAME}.app"
CONTENTS="$APP_DIR/Contents"
MACOS_DIR="$CONTENTS/MacOS"
RES_DIR="$CONTENTS/Resources"
mkdir -p "$MACOS_DIR" "$RES_DIR"
for name in "${BIN_DIR_NAMES[@]}"; do
    [[ -f "$SLICE_DIR/$name" ]] || die "缺少二进制: $SLICE_DIR/$name"
    install -m 0755 "$SLICE_DIR/$name" "$MACOS_DIR/$name"
done
printf 'APPL????' > "$CONTENTS/PkgInfo"

# 用 Python plistlib 渲染模板，避免 sed 替换 XML 时的转义问题。
python3 - "$PLIST_TEMPLATE" "$CONTENTS/Info.plist" "$SHORT_VERSION" <<'PY'
import plistlib, sys
src, dst, ver = sys.argv[1], sys.argv[2], sys.argv[3]
with open(src, "rb") as f:
    text = f.read().decode("utf-8")
text = text.replace("@CFBundleShortVersionString@", ver).replace("@CFBundleVersion@", ver)
plist = plistlib.loads(text.encode("utf-8"))
if plist.get("CFBundleExecutable") != "letgo":
    raise SystemExit("Info.plist 模板的 CFBundleExecutable 必须是 letgo")
with open(dst, "wb") as f:
    f.write(plistlib.dumps(plist, fmt=plistlib.FMT_XML, sort_keys=False))
PY
if command -v plutil >/dev/null 2>&1 && [[ "$HOST_OS" == "Darwin" ]]; then
    plutil -lint "$CONTENTS/Info.plist" >/dev/null || die "Info.plist 校验失败"
fi

# ---------------------------------------------------------------------------
# 生成 AppIcon.icns
# macOS 上用 sips + iconutil 生成全尺寸 iconset；其他平台（--stage-only）
# 回退到把 1024px PNG 直接封装成标准 ICNS ic10 块，便于本地结构校验。
# ---------------------------------------------------------------------------

ICNS_PATH="$RES_DIR/AppIcon.icns"
if command -v iconutil >/dev/null 2>&1 && command -v sips >/dev/null 2>&1; then
    ICONSET_DIR="$APP_STAGE/AppIcon.iconset"
    mkdir -p "$ICONSET_DIR"
    for spec in \
        "icon_16x16.png:16" \
        "icon_16x16@2x.png:32" \
        "icon_32x32.png:32" \
        "icon_32x32@2x.png:64" \
        "icon_128x128.png:128" \
        "icon_128x128@2x.png:256" \
        "icon_256x256.png:256" \
        "icon_256x256@2x.png:512" \
        "icon_512x512.png:512" \
        "icon_512x512@2x.png:1024"; do
        fname="${spec%%:*}"
        px="${spec##*:}"
        sips -z "$px" "$px" "$ICON_PNG" --out "$ICONSET_DIR/$fname" >/dev/null
    done
    iconutil -c icns "$ICONSET_DIR" -o "$ICNS_PATH"
else
    python3 - "$ICON_PNG" "$ICNS_PATH" <<'PY'
import struct, sys
src, dst = sys.argv[1], sys.argv[2]
png = open(src, "rb").read()
chunk_type = b"ic10"  # 1024x1024 PNG chunk
chunk = chunk_type + struct.pack(">I", len(png) + 8) + png
data = b"icns" + struct.pack(">I", len(chunk) + 8) + chunk
open(dst, "wb").write(data)
PY
fi
chmod 0644 "$ICNS_PATH" "$CONTENTS/Info.plist" "$CONTENTS/PkgInfo"
install -m 0644 "$REPO_ROOT/internal/ui/assets/fonts/LXGWMarkerGothic-OFL.txt" \
    "$RES_DIR/LXGWMarkerGothic-OFL.txt"

# ---------------------------------------------------------------------------
# 代码签名（在组装完所有资源与子进程二进制之后进行）
# ---------------------------------------------------------------------------

if [[ "$STAGE_ONLY" == "0" ]]; then
    log_step "代码签名 .app（identity=${SIGN_IDENTITY}）"
    sign_args=(--force --sign "$SIGN_IDENTITY")
    if [[ "$SIGN_IDENTITY" != "-" ]]; then
        sign_args+=(--options runtime --timestamp)
    fi
    # 先签内部可执行文件，再签外层 bundle，避免 --deep 覆盖嵌套二进制权限。
    for name in letgo-ui letgo-engine letgo-tui letgo-search letgo; do
        codesign "${sign_args[@]}" "$MACOS_DIR/$name"
    done
    codesign "${sign_args[@]}" "$APP_DIR"
    codesign --verify --deep --strict --verbose=2 "$APP_DIR"
fi

# ---------------------------------------------------------------------------
# 生成安装包产物
# ---------------------------------------------------------------------------

ARTIFACTS=()
STAGE_ONLY_DIR=""

if [[ "$STAGE_ONLY" == "1" ]]; then
    STAGE_ONLY_DIR="$OUTPUT_DIR/${APP_NAME}.app"
    rm -rf "$STAGE_ONLY_DIR"
    if [[ "$HOST_OS" == "Darwin" ]]; then
        ditto "$APP_DIR" "$STAGE_ONLY_DIR"
    else
        cp -R "$APP_DIR" "$STAGE_ONLY_DIR"
    fi
    ARTIFACTS+=("$STAGE_ONLY_DIR")
fi

if [[ "$WANT_DMG" == "1" ]]; then
    log_step "生成 DMG 安装包"
    DMG_SRC="$APP_STAGE/dmg-src"
    mkdir -p "$DMG_SRC"
    ditto --noclone "$APP_DIR" "$DMG_SRC/${APP_NAME}.app"
    ln -s /Applications "$DMG_SRC/Applications"
    DMG_PATH="$OUTPUT_DIR/${FILE_BASE}.dmg"
    rm -f "$DMG_PATH"
    hdiutil create -volname "${APP_NAME} ${SHORT_VERSION}" -srcfolder "$DMG_SRC" -ov -format UDZO "$DMG_PATH" >/dev/null
    if [[ "$SIGN_IDENTITY" != "-" ]]; then
        codesign --force --timestamp --sign "$SIGN_IDENTITY" "$DMG_PATH"
    fi
    if [[ -n "$NOTARIZE_PROFILE" ]]; then
        log_step "公证 DMG 并 stapler 票据（profile=${NOTARIZE_PROFILE}）"
        xcrun notarytool submit "$DMG_PATH" --keychain-profile "$NOTARIZE_PROFILE" --wait
        xcrun stapler staple "$DMG_PATH"
    fi
    ARTIFACTS+=("$DMG_PATH")
fi

if [[ "$WANT_ZIP" == "1" ]]; then
    log_step "生成 ZIP 包"
    ZIP_PATH="$OUTPUT_DIR/${FILE_BASE}.zip"
    rm -f "$ZIP_PATH"
    ditto -c -k --sequesterRsrc --keepParent "$APP_DIR" "$ZIP_PATH"
    ARTIFACTS+=("$ZIP_PATH")
fi

if [[ "$WANT_PKG" == "1" ]]; then
    log_step "生成 PKG 安装包"
    PKG_PATH="$OUTPUT_DIR/${FILE_BASE}.pkg"
    rm -f "$PKG_PATH"
    pkg_args=(--component "$APP_DIR" --install-location /Applications
              --identifier "$BUNDLE_ID" --version "$SHORT_VERSION" "$PKG_PATH")
    if [[ -n "$INSTALLER_SIGN_IDENTITY" ]]; then
        pkg_args=(--sign "$INSTALLER_SIGN_IDENTITY" "${pkg_args[@]}")
    fi
    pkgbuild "${pkg_args[@]}" >/dev/null
    ARTIFACTS+=("$PKG_PATH")
fi

# 清理非 universal 或残留的临时二进制构建目录（保留便于 --skip-build 复用）
log_step "完成，产物如下"
for a in "${ARTIFACTS[@]}"; do
    if [[ -d "$a" ]]; then
        size_kb="$(du -sk "$a" | awk '{print $1}')"
        printf '    %s (%s KB)\n' "$a" "$size_kb"
    else
        size_kb="$(du -k "$a" | awk '{print $1}')"
        printf '    %s (%s KB)\n' "$a" "$size_kb"
    fi
done
