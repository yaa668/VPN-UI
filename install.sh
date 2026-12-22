#!/usr/bin/env bash
set -Eeuo pipefail

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[0;33m'; RESET='\033[0m'
log(){ echo -e "${GREEN}[VPN-UI]${RESET} $*"; }
warn(){ echo -e "${YELLOW}[VPN-UI]${RESET} $*" >&2; }
fail(){ echo -e "${RED}[VPN-UI ERROR]${RESET} $*" >&2; exit 1; }
trap 'fail "安装失败，错误行：$LINENO。现有数据库不会被主动删除。"' ERR

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="/usr/local/x-ui"
DB_FILE="/etc/x-ui/x-ui.db"
UPSTREAM_VERSION="0.3.2"
PANEL_PORT=""
BASE_PATH=""
ADMIN_USER=""
ADMIN_PASS=""
UPGRADE=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --upgrade) UPGRADE=1; shift ;;
    --port) PANEL_PORT="${2:-}"; shift 2 ;;
    --base-path) BASE_PATH="${2:-}"; shift 2 ;;
    --username) ADMIN_USER="${2:-}"; shift 2 ;;
    --password) ADMIN_PASS="${2:-}"; shift 2 ;;
    --help)
      echo "Usage: bash install.sh [--upgrade] [--port PORT] [--base-path /path/] [--username USER] [--password PASS]"
      exit 0 ;;
    *) fail "未知参数：$1" ;;
  esac
done

[[ $EUID -eq 0 ]] || fail "请使用 root 用户运行。"
[[ -f "$SCRIPT_DIR/go.mod" && -f "$SCRIPT_DIR/main.go" ]] || fail "请在完整 VPN-UI 源码目录中运行本脚本。"

if [[ ! -f /etc/os-release ]]; then fail "无法识别操作系统。"; fi
. /etc/os-release
case "${ID:-}" in
  ubuntu|debian) ;;
  *) fail "当前首期安装器仅支持 Ubuntu / Debian，检测到：${PRETTY_NAME:-unknown}" ;;
esac

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) fail "暂不支持 CPU 架构：$ARCH" ;;
esac

# The universal vpn-ui.tar.gz contains prebuilt panel and Xray binaries for
# both supported architectures. Source installs can still fall back to build.
PREBUILT_DIR="$SCRIPT_DIR/dist/linux-$ARCH"
PREBUILT_APP="$PREBUILT_DIR/x-ui"
PREBUILT_BIN_DIR="$PREBUILT_DIR/bin"
USE_PREBUILT=0
if [[ -x "$PREBUILT_APP" &&
      -x "$PREBUILT_BIN_DIR/xray-linux-$ARCH" &&
      -s "$PREBUILT_BIN_DIR/geoip.dat" &&
      -s "$PREBUILT_BIN_DIR/geosite.dat" ]]; then
  USE_PREBUILT=1
  log "检测到 Linux $ARCH 预编译程序，将直接安装，无需在服务器编译。"
else
  log "未检测到完整预编译程序包，将使用源码编译安装模式。"
fi

if [[ -f "$DB_FILE" && $UPGRADE -eq 1 && -z "$PANEL_PORT$BASE_PATH$ADMIN_USER$ADMIN_PASS" ]]; then
  log "检测到已有 x-ui 数据库，升级时保留原端口、访问路径和管理员账号。"
else
  if [[ -t 0 ]]; then
    [[ -n "$PANEL_PORT" ]] || read -r -p "面板端口 [2053]: " PANEL_PORT
    PANEL_PORT="${PANEL_PORT:-2053}"
    [[ -n "$BASE_PATH" ]] || read -r -p "后台访问路径 [/vpnui/]: " BASE_PATH
    BASE_PATH="${BASE_PATH:-/vpnui/}"
    [[ -n "$ADMIN_USER" ]] || read -r -p "后台登录账号 [vpnadmin]: " ADMIN_USER
    ADMIN_USER="${ADMIN_USER:-vpnadmin}"
    if [[ -z "$ADMIN_PASS" ]]; then
      while true; do
        read -r -s -p "后台登录密码（至少 6 位）: " ADMIN_PASS; echo
        [[ ${#ADMIN_PASS} -ge 6 ]] || { warn "管理员密码至少需要 6 位，请重新输入。"; ADMIN_PASS=""; continue; }
        read -r -s -p "再次输入密码: " PASS_CONFIRM; echo
        [[ "$ADMIN_PASS" == "$PASS_CONFIRM" ]] || { warn "两次密码不一致，请重新输入。"; ADMIN_PASS=""; continue; }
        break
      done
    fi
  elif [[ -f "$DB_FILE" && $UPGRADE -eq 1 ]]; then
    log "非交互升级仅修改显式传入的设置。"
  elif [[ -n $PANEL_PORT && -n $BASE_PATH && -n $ADMIN_USER && -n $ADMIN_PASS ]]; then
    log "已提供完整的非交互安装参数。"
  else
    fail "首次安装需要交互设置账号密码；非交互安装请传入 --port、--base-path、--username、--password。"
  fi
fi

if [[ -n "$PANEL_PORT" ]]; then
  [[ "$PANEL_PORT" =~ ^[0-9]+$ ]] && (( PANEL_PORT >= 1 && PANEL_PORT <= 65535 )) || fail "面板端口无效。"
fi
if [[ -n "$BASE_PATH" ]]; then
  [[ "$BASE_PATH" == /* ]] || BASE_PATH="/$BASE_PATH"
  [[ "$BASE_PATH" == */ ]] || BASE_PATH="$BASE_PATH/"
  [[ "$BASE_PATH" == "/" || "$BASE_PATH" =~ ^/[A-Za-z0-9._~/-]+/$ ]] || fail "访问路径只允许字母、数字、点、下划线、波浪线、连字符和斜杠。"
  [[ "$BASE_PATH" != *".."* && "$BASE_PATH" != *"//"* ]] || fail "访问路径不能包含 .. 或连续斜杠。"
fi
if [[ -n "$ADMIN_USER" ]]; then
  [[ "$ADMIN_USER" =~ ^[A-Za-z0-9_.-]{3,64}$ ]] || fail "管理员账号格式无效（3-64 位字母、数字、点、下划线或连字符）。"
fi
if [[ -n "$ADMIN_PASS" ]]; then
  [[ ${#ADMIN_PASS} -ge 6 ]] || fail "管理员密码至少需要 6 位。"
fi

exec 9>/run/vpn-ui-install.lock
flock -n 9 || fail "已有安装或回滚任务在运行。"
HAD_IPSEC=0
if dpkg-query -W -f='${db:Status-Status}' libreswan 2>/dev/null | grep -qx installed; then
  HAD_IPSEC=1
fi
PREEXISTING_XL2TPD_ACTIVE=0
if command -v systemctl >/dev/null 2>&1 && { systemctl is-active --quiet xl2tpd 2>/dev/null || systemctl is-enabled --quiet xl2tpd 2>/dev/null; }; then
  PREEXISTING_XL2TPD_ACTIVE=1
fi

log "安装系统依赖和 VPN 服务端程序。"
export DEBIAN_FRONTEND=noninteractive
apt-get update

# Migrate the IPsec daemon from strongSwan to the Libreswan backend used by
# hwdsl2/setup-ipsec-vpn. Preserve the old configuration before removing the
# conflicting daemon packages; VPN-UI regenerates only its own managed files.
SWAN_PACKAGES=()
MIGRATED_STRONGSWAN=0
while IFS= read -r package; do
  package_name="${package%%:*}"
  case "$package_name" in
    strongswan|strongswan-*|charon-systemd) SWAN_PACKAGES+=("$package_name"); MIGRATED_STRONGSWAN=1 ;;
  esac
done < <(dpkg-query -W -f='${binary:Package}\n' 2>/dev/null || true)
if (( ${#SWAN_PACKAGES[@]} > 0 )); then
  IPSEC_BACKUP_DIR="/root/vpn-ui-backups/ipsec-before-libreswan-$(date +%Y%m%d-%H%M%S)"
  mkdir -p "$IPSEC_BACKUP_DIR"
  for item in /etc/ipsec.conf /etc/ipsec.secrets /etc/ipsec.d; do
    [[ -e "$item" ]] && cp -a "$item" "$IPSEC_BACKUP_DIR/"
  done
  log "已备份原 strongSwan 配置到 $IPSEC_BACKUP_DIR。"
  systemctl stop strongswan-starter.service strongswan.service charon-systemd.service 2>/dev/null || true
  apt-get remove -y "${SWAN_PACKAGES[@]}"
fi

BASE_PACKAGES=(ca-certificates curl wget tar unzip libreswan xl2tpd ppp iptables iproute2 openssl procps kmod)
if [[ "$USE_PREBUILT" -eq 0 ]]; then
  BASE_PACKAGES+=(git build-essential pkg-config golang-go)
fi
if [[ $UPGRADE == 1 ]]; then
  apt-get install --no-upgrade -y "${BASE_PACKAGES[@]}"
else
  apt-get install -y "${BASE_PACKAGES[@]}"
fi
if [[ $HAD_IPSEC == 0 ]]; then
  systemctl disable --now ipsec.service 2>/dev/null || true
fi

if [[ "$MIGRATED_STRONGSWAN" -eq 1 ]]; then
  # The old strongSwan snippets are backed up above. Move legacy top-level
  # *.conf / *.secrets files out of Libreswan's include glob so incompatible
  # directives or stale PSKs cannot break the new backend.
  if [[ -d /etc/ipsec.d ]]; then
    LEGACY_IPSEC_SNIPPETS="$IPSEC_BACKUP_DIR/disabled-ipsec.d"
    mkdir -p "$LEGACY_IPSEC_SNIPPETS"
    while IFS= read -r -d '' legacy_file; do
      mv -- "$legacy_file" "$LEGACY_IPSEC_SNIPPETS/"
    done < <(find /etc/ipsec.d -maxdepth 1 \( -type f -o -type l \) \
      \( -name '*.conf' -o -name '*.secrets' \) -print0)
  fi

  # The previous secrets file is preserved in the backup. Start with an empty
  # Libreswan secrets file; VPN-UI will write current encrypted DB credentials
  # into its managed block when the panel starts and applies enabled inbounds.
  cat >/etc/ipsec.secrets <<'IPSEC_SECRETS'
# Managed PSK entries are written by VPN-UI.
IPSEC_SECRETS
  chmod 0600 /etc/ipsec.secrets

  # Keep Libreswan stopped until VPN-UI has regenerated configuration from
  # the existing inbound database. The panel will enable it when required.
  systemctl disable --now ipsec.service 2>/dev/null || true

  # strongSwan's charondebug directives are not Libreswan options. Install a
  # clean base config; only the new VPN-UI snippet remains in the include glob.
  cat >/etc/ipsec.conf <<'IPSEC'
config setup
    uniqueids=no
    ikev1-policy=accept

include /etc/ipsec.d/*.conf
IPSEC
fi

# A newly installed xl2tpd package may start its default daemon. Keep it off
# until the administrator explicitly enables L2TP in the VPN-UI panel.
if [[ $PREEXISTING_XL2TPD_ACTIVE -eq 0 ]]; then
  systemctl disable --now xl2tpd 2>/dev/null || true
fi

TMP_DIR="$(mktemp -d /tmp/vpn-ui-install.XXXXXX)"
SNAPSHOT=""
RESTORE_ON_ERROR=0
cleanup(){
  local status=$?
  trap - EXIT ERR
  if [[ $status != 0 && $RESTORE_ON_ERROR == 1 ]]; then
    warn "升级未通过，正在恢复原程序和服务。"
    bash "$SNAPSHOT/restore.sh" auto || warn "自动回滚未完成，请检查日志并执行 bash $SNAPSHOT/restore.sh"
  fi
  rm -rf "$TMP_DIR"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

if [[ "$USE_PREBUILT" -eq 1 ]]; then
  log "使用程序包内 Linux $ARCH 预编译面板和 Xray 运行文件。"
  install -m 0755 "$PREBUILT_APP" "$TMP_DIR/x-ui"
  RUNTIME_BIN_DIR="$PREBUILT_BIN_DIR"
else
  if ! command -v go >/dev/null 2>&1; then fail "Go 工具链安装失败。"; fi
  GO_VERSION="$(go env GOVERSION | sed 's/^go//')"
  log "使用 Go ${GO_VERSION} 编译 VPN-UI。"

  log "下载原版 x-ui 0.3.2 运行资源（Xray 和 Geo 数据）。"
  ARCHIVE="$TMP_DIR/x-ui-linux-${ARCH}.tar.gz"
  curl -fL --retry 3 --connect-timeout 15 "https://github.com/vaxilu/x-ui/releases/download/${UPSTREAM_VERSION}/x-ui-linux-${ARCH}.tar.gz" -o "$ARCHIVE"
  mkdir -p "$TMP_DIR/upstream"
  tar -xzf "$ARCHIVE" -C "$TMP_DIR/upstream"
  UPSTREAM_ROOT="$(find "$TMP_DIR/upstream" -type f -name x-ui.sh -printf '%h\n' | head -n 1)"
  [[ -n "$UPSTREAM_ROOT" && -d "$UPSTREAM_ROOT/bin" ]] || fail "无法识别原版 x-ui 运行资源压缩包。"
  [[ -x "$UPSTREAM_ROOT/bin/xray-linux-${ARCH}" || -f "$UPSTREAM_ROOT/bin/xray-linux-${ARCH}" ]] || fail "上游压缩包缺少当前架构的 Xray 程序。"

  log "编译保留原版功能并扩展 VPN 管理的面板程序。"
  cd "$SCRIPT_DIR"
  go mod download
  GOMAXPROCS=2 go build -p 1 -trimpath -o "$TMP_DIR/x-ui" .
  RUNTIME_BIN_DIR="$UPSTREAM_ROOT/bin"
fi

log "安装程序文件。"
"$TMP_DIR/x-ui" -v
if [[ -x "$INSTALL_DIR/x-ui" ]]; then
  SNAPSHOT=$(bash "$SCRIPT_DIR/vpn/upgrade-snapshot.sh" snapshot)
  log "需要回滚时执行 bash $SNAPSHOT/restore.sh"
  systemctl stop x-ui.service
  RESTORE_ON_ERROR=1
elif systemctl is-active --quiet x-ui.service; then
  fail "发现其他运行中的 x-ui 服务，请先核对安装路径。"
fi
if [[ -f "$DB_FILE" ]]; then
  if [[ -z $SNAPSHOT ]]; then
    mkdir -p /root/vpn-ui-backups
    SNAPSHOT=$(mktemp -d /root/vpn-ui-backups/data-XXXXXXXX)
  fi
  cp -a /etc/x-ui "$SNAPSHOT/data"
  log "已备份数据库、配置和凭据到 $SNAPSHOT/data。"
fi
mkdir -p "$INSTALL_DIR/bin" /etc/x-ui
install -m 0755 "$TMP_DIR/x-ui" "$INSTALL_DIR/x-ui"
if [[ $UPGRADE == 1 && -x "$INSTALL_DIR/bin/xray-linux-$ARCH" &&
      -s "$INSTALL_DIR/bin/geoip.dat" && -s "$INSTALL_DIR/bin/geosite.dat" ]]; then
  log "保留现有 Xray 内核与 Geo 数据。"
else
  cp -a "$RUNTIME_BIN_DIR/." "$INSTALL_DIR/bin/"
fi
cp -a "$SCRIPT_DIR/config" "$INSTALL_DIR/"
cp -a "$SCRIPT_DIR/vpn" "$INSTALL_DIR/"
install -m 0644 "$SCRIPT_DIR/x-ui.service" /etc/systemd/system/x-ui.service
install -m 0644 "$SCRIPT_DIR/vpn/vpn-ui-firewall.service" /etc/systemd/system/vpn-ui-firewall.service
install -m 0755 "$SCRIPT_DIR/x-ui.sh" /usr/bin/x-ui
sed -i 's#bash <(curl -Ls https://raw.githubusercontent.com/vaxilu/x-ui/master/install.sh)#bash /usr/local/x-ui/install.sh --upgrade#g' /usr/bin/x-ui

# Keep a complete source copy on the server so the x-ui menu can upgrade the
# custom build without falling back to the upstream, unmodified installer.
mkdir -p "$TMP_DIR/source"
tar --exclude=.git -C "$SCRIPT_DIR" -cf - . | tar -C "$TMP_DIR/source" -xf -
rm -rf "$INSTALL_DIR/source"
mv "$TMP_DIR/source" "$INSTALL_DIR/source"
chmod 0755 "$INSTALL_DIR/source/install.sh"
cat >"$INSTALL_DIR/install.sh" <<'WRAPPER'
#!/usr/bin/env bash
exec bash /usr/local/x-ui/source/install.sh "$@"
WRAPPER
chmod 0755 "$INSTALL_DIR/install.sh"
if [[ -f "$INSTALL_DIR/source/upgrade.sh" ]]; then install -m 0755 "$INSTALL_DIR/source/upgrade.sh" "$INSTALL_DIR/upgrade.sh"; fi
if [[ -f "$INSTALL_DIR/source/backup.sh" ]]; then install -m 0755 "$INSTALL_DIR/source/backup.sh" "$INSTALL_DIR/backup.sh"; fi
if [[ -f "$INSTALL_DIR/source/uninstall.sh" ]]; then install -m 0755 "$INSTALL_DIR/source/uninstall.sh" "$INSTALL_DIR/uninstall.sh"; fi
chmod 0755 "$INSTALL_DIR/x-ui" "$INSTALL_DIR/bin/xray-linux-${ARCH}" "$INSTALL_DIR/vpn/firewall.sh" "$INSTALL_DIR/vpn/l2tp-performance.sh"

# Initialize the L2TP-only performance profile once. Existing values are
# deliberately preserved across upgrades and are never stored in the DB.
PERFORMANCE_CONFIG="/etc/x-ui/vpn-ui-l2tp-performance.env"
mkdir -p /etc/x-ui
if [[ ! -e "$PERFORMANCE_CONFIG" ]]; then
  cat >"$PERFORMANCE_CONFIG" <<'L2TP_PERFORMANCE'
# Managed by VPN-UI. MTU/MRU range: 1200-1400.
L2TP_MTU=1360
L2TP_MRU=1360
L2TP_MSS_CLAMP=true
L2TP_PERFORMANCE
  chmod 0600 "$PERFORMANCE_CONFIG"
  log "已初始化 L2TP 性能配置（MTU/MRU 1360，TCP MSS clamp 开启）。"
else
  chmod 0600 "$PERFORMANCE_CONFIG"
  log "已保留现有 L2TP 性能配置，不覆盖原有 MTU/MRU。"
fi
chown -R root:root "$INSTALL_DIR"

if [[ -n "$PANEL_PORT$BASE_PATH$ADMIN_USER$ADMIN_PASS" ]]; then
  log "写入自定义面板端口、访问路径和管理员账号。"
  SETTING_ARGS=()
  [[ -n "$PANEL_PORT" ]] && SETTING_ARGS+=(-port "$PANEL_PORT")
  [[ -n "$ADMIN_USER" ]] && SETTING_ARGS+=(-username "$ADMIN_USER")
  [[ -n "$ADMIN_PASS" ]] && SETTING_ARGS+=(-password "$ADMIN_PASS")
  [[ -n "$BASE_PATH" ]] && SETTING_ARGS+=(-basePath "$BASE_PATH")
  "$INSTALL_DIR/x-ui" setting "${SETTING_ARGS[@]}"
fi

cat >/etc/sysctl.d/99-vpn-ui.conf <<'SYSCTL'
net.ipv4.ip_forward=1
net.ipv4.conf.all.rp_filter=0
net.ipv4.conf.default.rp_filter=0
net.ipv4.conf.all.accept_redirects=0
net.ipv4.conf.default.accept_redirects=0
net.ipv4.conf.all.send_redirects=0
net.ipv4.conf.default.send_redirects=0
SYSCTL
sysctl -p /etc/sysctl.d/99-vpn-ui.conf >/dev/null

systemctl daemon-reload
systemctl enable x-ui.service
systemctl enable vpn-ui-firewall.service
systemctl restart vpn-ui-firewall.service
systemctl restart x-ui.service
bash "$INSTALL_DIR/vpn/verify-startup.sh"
RESTORE_ON_ERROR=0
log "面板和转发服务已设为开机启动，Xray 及已启用的 VPN 服务通过启动检查。"

if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  [[ -n "$PANEL_PORT" ]] && ufw allow "${PANEL_PORT}/tcp" >/dev/null || true
  ufw allow 500/udp >/dev/null || true
  ufw allow 4500/udp >/dev/null || true
  ufw allow 1701/udp >/dev/null || true
fi

echo
log "VPN-UI 安装完成。"
if [[ -n "$PANEL_PORT" && -n "$BASE_PATH" ]]; then
  echo "后台地址：http://服务器IP:${PANEL_PORT}${BASE_PATH}"
else
  echo "后台端口、访问路径和账号设置已保留原数据库配置。"
fi
echo "命令行管理：x-ui"
echo "日志查看：journalctl -u x-ui -f"
echo "VPN 协议：L2TP（默认无 IPsec，可选 PSK 加密）、IKEv2/IPSec PSK"
echo "请按实际启用的协议在云服务器安全组放行端口：普通 L2TP 为所设 UDP 端口（默认 1701）；启用 L2TP/IPsec 或 IKEv2 时还需 UDP 500、4500。"
echo "注意：IKEv2 PSK 的手机连接参数在 VPN-UI 后台的“VPN 协议管理”页面配置。"
echo
