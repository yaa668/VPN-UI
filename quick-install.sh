#!/usr/bin/env bash
# VPN-UI one-line installer / upgrader.
# Usage:
#   bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh)
#   bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh) --upgrade
set -Eeuo pipefail

GREEN='\033[0;32m'
YELLOW='\033[0;33m'
RED='\033[0;31m'
RESET='\033[0m'
log()  { printf "${GREEN}[VPN-UI]${RESET} %s\n" "$*"; }
warn() { printf "${YELLOW}[VPN-UI]${RESET} %s\n" "$*" >&2; }
fail() { printf "${RED}[VPN-UI ERROR]${RESET} %s\n" "$*" >&2; exit 1; }

RELEASE_URL="https://github.com/yaa668/VPN-UI/releases/download/latest"
L2TP_ONLY=false
if [[ "${1:-}" == "--l2tp-rc" ]]; then
  [[ $# -eq 2 && $2 =~ ^[0-9a-f]{40}$ ]] || fail "需要完整的 L2TP 候选版本提交 SHA"
  RELEASE_URL="https://github.com/yaa668/VPN-UI/releases/download/l2tp-runtime-rc-$2"
  L2TP_ONLY=true
fi
TMP_DIR=""

cleanup() {
  if [[ -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then
    rm -rf -- "$TMP_DIR"
  fi
}
trap cleanup EXIT

if [[ "${1:-}" == "--help" || "${1:-}" == "-h" ]]; then
  cat <<'HELP'
VPN-UI one-line installer

First install:
  bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh)

Upgrade (keeps the existing database and panel settings):
  bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh) --upgrade

Optional installer arguments:
  --port PORT
  --base-path /PATH/
  --username USER
  --password PASSWORD
HELP
  exit 0
fi

[[ "$EUID" -eq 0 ]] || fail "请使用 root 用户运行，例如先执行 sudo -i。"
command -v curl >/dev/null 2>&1 || fail "缺少 curl，请先安装 curl。"
command -v tar >/dev/null 2>&1 || fail "缺少 tar，请先安装 tar。"
command -v sha256sum >/dev/null 2>&1 || fail "缺少 sha256sum，请先安装 coreutils。"

if [[ ! -r /etc/os-release ]]; then
  fail "无法识别操作系统；当前安装器支持 Debian / Ubuntu。"
fi
. /etc/os-release
case "${ID:-}" in
  debian|ubuntu) ;;
  *) fail "当前安装器支持 Debian / Ubuntu，检测到：${PRETTY_NAME:-unknown}" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) fail "暂不支持 CPU 架构：$(uname -m)" ;;
esac

TMP_DIR="$(mktemp -d -t vpn-ui-bootstrap.XXXXXX)"
ARCHIVE="$TMP_DIR/vpn-ui.tar.gz"
CHECKSUM="$TMP_DIR/vpn-ui.tar.gz.sha256"

log "检测到系统：${PRETTY_NAME:-Debian/Ubuntu}；CPU 架构：$ARCH"
log "正在从 GitHub VPN-UI 下载完整安装包……"
curl -fL --retry 3 --connect-timeout 15 "$RELEASE_URL/vpn-ui.tar.gz" -o "$ARCHIVE"
curl -fL --retry 3 --connect-timeout 15 "$RELEASE_URL/vpn-ui.tar.gz.sha256" -o "$CHECKSUM"

log "正在校验安装包 SHA256……"
(
  cd "$TMP_DIR"
  sha256sum --check --status "$(basename "$CHECKSUM")" ||
    fail "SHA256 校验失败，安装包可能损坏；已停止安装。"
)
log "SHA256 校验通过。"

tar -tzf "$ARCHIVE" >/dev/null || fail "安装包不是有效的 gzip/tar 文件。"
tar -xzf "$ARCHIVE" -C "$TMP_DIR"

PACKAGE_DIR="$TMP_DIR/vpn-ui"
[[ -s "$PACKAGE_DIR/install.sh" ]] || fail "安装包缺少 install.sh。"
[[ -s "$PACKAGE_DIR/go.mod" && -s "$PACKAGE_DIR/main.go" ]] || fail "安装包源码结构不完整。"
[[ -x "$PACKAGE_DIR/dist/linux-$ARCH/x-ui" ]] || fail "安装包缺少当前架构（$ARCH）的预编译面板程序。"
[[ -x "$PACKAGE_DIR/dist/linux-$ARCH/bin/xray-linux-$ARCH" ]] || fail "安装包缺少当前架构（$ARCH）的 Xray 运行文件。"

if "$L2TP_ONLY"; then
  exec_script="$PACKAGE_DIR/vpn/l2tp-upgrade.sh"
  [[ -s "$exec_script" ]] || fail "缺少 L2TP 专项升级脚本。"
  bash "$exec_script"
  exit 0
fi
log "安装包验证完成，开始执行 VPN-UI 安装程序。"
log "首次安装将提示设置面板端口、访问路径、管理员账号和密码。"
log "升级请附加 --upgrade；现有数据库和面板配置将按安装器逻辑保留并备份。"

if bash "$PACKAGE_DIR/install.sh" "$@"; then
  log "VPN-UI 安装程序执行完成。"
else
  status=$?
  fail "VPN-UI 安装失败（退出码：$status）。请检查安装输出和 journalctl -u x-ui。"
fi
