#!/usr/bin/env bash
# 打 macOS 发布物：GTasks.app + DMG。
#
# 用法:   ./scripts/build-macos.sh <版本号> [架构]
#   版本号: 例如 1.0.0
#   架构:   amd64 | arm64（默认取本机 GOARCH）
#
# 产物（build/bin/）:
#   gtasks-<ver>-macos-<x64|arm64>.dmg   首装安装包
#   gtasks-<ver>-macos-<x64|arm64>.bin   自升级裸二进制（internal/update 原地替换用）
#
# 依赖: Go 1.26+、Xcode Command Line Tools（cgo）、hdiutil（macOS 自带）。
# 只能在 macOS 上跑；另一个架构可以交叉编译（GOARCH 交给 Xcode 的 clang -arch）。
#
# 这个脚本是 macOS 打包步骤的唯一事实来源，.github/workflows/build.yml 直接调它，
# 保证 CI 与本机产出一致。bundle 的组装（Info.plist / icns / 版本号）复用
# build/macos-bundle.sh。
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${1:?需要版本号，例如 1.0.0}"
ARCH="${2:-$(go env GOARCH)}"
case "$ARCH" in
  amd64) ASSET_ARCH="x64" ;;
  arm64) ASSET_ARCH="arm64" ;;
  *) echo "不支持的架构: $ARCH（只支持 amd64|arm64）" >&2; exit 1 ;;
esac

if [ "$(go env GOOS)" != "darwin" ]; then
  echo "本脚本只能在 macOS 上运行（需要 hdiutil / iconutil）。" >&2
  exit 1
fi

mkdir -p build/bin
DMG_NAME="gtasks-${VERSION}-macos-${ASSET_ARCH}.dmg"
STAGING="$(mktemp -d)"
trap 'rm -rf "$STAGING"' EXIT

# --- 组装 .app（版本号同时写进二进制与 Info.plist）
# ld 的 "newer macOS version" 告警是 Wails cgo 的既有噪声，不影响产物。
GOARCH="$ARCH" CGO_ENABLED=1 bash build/macos-bundle.sh "$STAGING/GTasks.app" "$VERSION"

# --- 签名按架构分流（2026-12-20 实机验证，macOS 27.3 / Apple Silicon）：
# arm64：Apple Silicon 内核要求可执行页必须有有效签名，未签名 arm64 二进制 exec
# 时直接 SIGKILL（退出码 137），任何 Gatekeeper 旁路都救不回来——「内核会在 exec
# 时自动补 ad-hoc」的旧说法不成立。所以 arm64 显式重打 ad-hoc（内层二进制 + bundle）。
# 严格 MDM 的 arm64 机器上 ad-hoc 仍可能被 amfid 拒（-423），但那是不上 Developer ID
# 时的唯一可行解：不签必死。
# amd64：Intel 允许未签名执行，维持剥签名策略——严格 MDM 管控的 Intel Mac 上
# ad-hoc 会被 amfid 以 -423 拒绝，比不签更糟（实机验证过）。
if [ "$ARCH" = "arm64" ]; then
  codesign --force -s - "$STAGING/GTasks.app/Contents/MacOS/gtasks"
  codesign --force -s - "$STAGING/GTasks.app"
else
  codesign --remove-signature "$STAGING/GTasks.app" 2>/dev/null || true
  codesign --remove-signature "$STAGING/GTasks.app/Contents/MacOS/gtasks" 2>/dev/null || true
fi

# --- DMG 里放一份首启说明：按架构与 macOS 版本给出对应的首启路径。
cat > "$STAGING/READ ME FIRST.txt" <<'TXT'
GTasks is not signed with an Apple Developer ID.

Apple Silicon (arm64) build - ad-hoc signed (required by the kernel):
If macOS blocks the first launch ("developer cannot be verified" / "damaged"):
    System Settings -> Privacy & Security -> Security section -> "Open Anyway"
    (macOS 14 or earlier: right-click GTasks.app -> Open -> Open)
Still stuck? Run the helper from the repo:
    scripts/run-first-installed-local-mac.sh

Intel (x64) build - intentionally unsigned (strict-MDM friendly):
    Right-click GTasks.app  ->  Open  ->  click "Open"
Do NOT run `xattr -cr` on the Intel build: stripping quarantine routes the
launch through the provenance path, which SIGKILLs unsigned binaries (137).

----------------------------------------------------------------------

GTasks 没有 Apple Developer ID 签名。

Apple Silicon（arm64）包——带 ad-hoc 签名（内核强制要求）：
首次启动若被 macOS 拦截（「无法验证开发者」/「已损坏」）：
    系统设置 -> 隐私与安全性 -> 安全性一栏 -> 「仍要打开」
    （macOS 14 及更早：右键 GTasks.app -> 打开 -> 再点「打开」）
还是不行就跑仓库里的修复脚本：
    scripts/run-first-installed-local-mac.sh

Intel（x64）包——故意不签名（对严格 MDM 友好）：
    右键 GTasks.app  ->  打开  ->  再点「打开」
不要对 Intel 包执行 `xattr -cr`：清掉隔离属性会走 provenance 校验路径，
未签名程序会被直接 SIGKILL（退出码 137）。
TXT
ln -s /Applications "$STAGING/Applications"

# --- 自升级资产：裸二进制。internal/update 的 matchPlatformAsset 在 darwin 上
# 只认 .bin（.dmg 是安装包，原地替换不了），命名必须保持 gtasks-<ver>-macos-<arch>.bin。
BIN_NAME="gtasks-${VERSION}-macos-${ASSET_ARCH}.bin"
cp "$STAGING/GTasks.app/Contents/MacOS/gtasks" "build/bin/${BIN_NAME}"

hdiutil create -volname "GTasks" -srcfolder "$STAGING" -ov -format UDZO \
  -imagekey zlib-level=9 "build/bin/${DMG_NAME}" >/dev/null

# --- 只给 amd64 DMG 打 com.apple.quarantine：未签名包必须走 Gatekeeper 首启
# 确认，而不是把未签名程序直接 SIGKILL 的 provenance 路径。浏览器下载的 DMG
# 本来就带这个属性，这里覆盖本机构建 / CI 上传后属性丢失的情况。
# arm64 不打：ad-hoc 签名本身就能活（无 quarantine 已实机验证）；macOS 27 上
# 这个 0083 戳被原样继承时反而触发 syspolicyd fail-closed SIGKILL。浏览器下载
# 会自己打 Safari 戳并经 Finder 安装转成已评估状态，不需要也不应该由我们伪造。
if [ "$ARCH" != "arm64" ]; then
  xattr -w com.apple.quarantine "0083;00000000;GTasks;|gtasks" "build/bin/${DMG_NAME}" 2>/dev/null || true
fi

echo
echo "已产出:"
echo "  build/bin/${DMG_NAME}"
echo "  build/bin/${BIN_NAME}"
