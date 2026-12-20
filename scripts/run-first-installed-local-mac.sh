#!/usr/bin/env bash
#
# run-first-installed-local-mac.sh
# 本地构建 / Release 安装的 macOS GTasks 首次启动修复脚本
# First-launch fix script for macOS GTasks installs
#
# 什么时候用这个脚本 / When to use this script
# ==========================================================
#
# 装完 GTasks 后 macOS 拒绝启动（「已损坏」/「无法验证开发者」/ 进程被 SIGKILL、
# 退出码 137）时跑一次。签名策略按架构分流（见 scripts/README.md 的 MDM 一节）：
#
#   arm64（Apple Silicon）：内核要求有效签名，未签名二进制 exec 即 SIGKILL，
#   任何 Gatekeeper 旁路都无效。本脚本重打 ad-hoc 签名（内层二进制 + bundle）、
#   清掉全部 xattr（含 quarantine）——带签名的 arm64 包走 provenance 路径也安全
#   （2026-12-20 实机验证，macOS 27.3）。
#
#   amd64（Intel）：允许未签名执行。维持「剥签名 + 清 xattr + 重打干净
#   quarantine」流程，让首启走 Gatekeeper 一次性确认而不是 provenance 路径
#   （严格 MDM 管控的 Intel Mac 上 ad-hoc 会被 amfid 以 -423 拒绝）。
#
# After macOS refuses to launch GTasks ("damaged" / "cannot verify developer" /
# SIGKILL exit 137), run this once. Signing is split by architecture:
# arm64 gets re-signed ad-hoc (the kernel kills unsigned arm64 code at exec);
# Intel keeps the unsigned + clean-quarantine flow for strict-MDM machines.
#
# 用法 / Usage:
#   ./scripts/run-first-installed-local-mac.sh [path-to-GTasks.app]
#   # 默认 / default: /Applications/GTasks.app
#
# 前提 / Prerequisites:
#   - GTasks 已从 DMG 拖到 /Applications（或显式传 .app 路径）
#   - codesign / xattr / lipo（macOS 自带）
#
# 注意 / Note:
#   - 只需首次运行一次，之后直接双击 .app 即可。
#     Only needed once per install; afterwards double-click the .app.
#   - arm64 包若首次双击被 Gatekeeper 拦（「无法验证开发者」），也可以不跑本脚本，
#     走 系统设置 → 隐私与安全性 → 「仍要打开」（macOS 15+ 取消了右键 → 打开旁路）。
#     On arm64 you may instead approve via System Settings -> Privacy & Security
#     -> "Open Anyway" (macOS 15+ removed the right-click -> Open bypass).
#

set -euo pipefail

APP="${1:-/Applications/GTasks.app}"
BIN="$APP/Contents/MacOS/gtasks"

if [ ! -d "$APP" ]; then
    echo "错误: $APP 不存在。请先从 DMG 拖到 /Applications。"
    echo "Error: $APP not found. Drag the app to /Applications from the DMG first."
    exit 1
fi

ARCHS="$(lipo -archs "$BIN" 2>/dev/null || true)"

case "$ARCHS" in
*arm64*)
    echo "arm64 包：重打 ad-hoc 签名 / arm64 build: re-signing ad-hoc..."
    codesign --force -s - "$BIN"
    codesign --force -s - "$APP"
    echo "清除 xattr（含 quarantine）/ Clearing xattrs (quarantine included)..."
    # com.apple.provenance 由系统管理，可能删不掉；带有效签名时它无害。
    # com.apple.provenance is system-managed and may resist removal; harmless
    # once a valid signature is present.
    xattr -cr "$APP" 2>/dev/null || true
    ;;
*)
    echo "Intel 包：剥签名 + 重打 quarantine / Intel build: strip + re-stamp..."
    codesign --remove-signature "$APP" 2>/dev/null || true
    codesign --remove-signature "$BIN" 2>/dev/null || true
    xattr -cr "$APP"
    xattr -w com.apple.quarantine "0083;00000000;GTasks;|gtasks" "$APP"
    ;;
esac

echo ""
echo "完成！正在启动应用... / Done! Launching app..."
open "$APP"
