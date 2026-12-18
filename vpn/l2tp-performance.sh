#!/usr/bin/env bash
set -Eeuo pipefail

CONFIG_FILE="${VPN_UI_L2TP_PERFORMANCE_CONFIG:-/etc/x-ui/vpn-ui-l2tp-performance.env}"
BACKUP_DIR="${VPN_UI_L2TP_PERFORMANCE_BACKUP_DIR:-/root/vpn-ui-backups/l2tp-performance}"
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP="$DIR/../x-ui"
source "$DIR/l2tp-diagnose.sh"
read_mode
DEFAULT_MTU=1360
DEFAULT_MRU=1360
DEFAULT_MSS_CLAMP=true

fail() { echo "[L2TP performance] ERROR: $*" >&2; exit 1; }
log() { echo "[L2TP performance] $*"; }
require_root() { [[ "$EUID" -eq 0 ]] || fail "请使用 root 用户运行。"; }

read_value() {
  local key="$1" fallback="$2" value=""
  if [[ -r "$CONFIG_FILE" ]]; then
    value="$(awk -F= -v key="$key" '{gsub(/^[[:space:]]+|[[:space:]]+$/, "", $1)} $1 == key {gsub(/^[[:space:]]+|[[:space:]]+$/, "", $2); value=$2} END {print value}' "$CONFIG_FILE")"
  fi
  printf '%s' "${value:-$fallback}"
}

write_override() {
  local key="L2TP_${mode}_MTU" tmp
  tmp="$(mktemp "${CONFIG_FILE}.tmp.XXXXXX")"
  if [[ -f "$CONFIG_FILE" ]]; then
    awk -F= -v key="$key" '{k=$1; gsub(/^[[:space:]]+|[[:space:]]+$/,"",k); if(k!=key) print}' "$CONFIG_FILE" >"$tmp"
  fi
  printf '%s=%s\n' "$key" "$1" >>"$tmp"
  mv -f "$tmp" "$CONFIG_FILE"
}

backup_config() {
  mkdir -p "$BACKUP_DIR"
  local stamp
  stamp="$(date +%Y%m%d-%H%M%S%N)"
  if [[ -f "$CONFIG_FILE" ]]; then
    cp -a "$CONFIG_FILE" "$BACKUP_DIR/vpn-ui-l2tp-performance.env.$stamp.bak"
  else
    printf 'ABSENT\n' >"$BACKUP_DIR/vpn-ui-l2tp-performance.env.$stamp.bak"
    chmod 0600 "$BACKUP_DIR/vpn-ui-l2tp-performance.env.$stamp.bak"
  fi
  saved="$BACKUP_DIR/vpn-ui-l2tp-performance.env.$stamp.bak"
  log "已备份原性能配置。"
}

restore_config_from() {
  local backup="$1"
  if grep -qx 'ABSENT' "$backup"; then
    rm -f "$CONFIG_FILE"
  else
    local tmp
    tmp="$(mktemp "${CONFIG_FILE}.tmp.XXXXXX")"
    install -m 0600 "$backup" "$tmp"
    mv -f "$tmp" "$CONFIG_FILE"
  fi
}

apply_runtime() {
  "$APP" l2tp-options || return 1
  bash "$DIR/firewall.sh" --mss-only || return 1
}

lock_profile() {
  require_root
  [[ "$enabled" == true ]] || fail "请先启用 L2TP。"
  [[ "$CONFIG_FILE" == /etc/x-ui/vpn-ui-l2tp-performance.env && -z "${VPN_UI_FIREWALL_CONFIG:-}" ]] ||
    fail "应用配置仅支持正式运行路径。"
  exec 9>/run/vpn-ui-l2tp.lock
  flock -n 9 || fail "已有 L2TP 调整在运行。"
}

verify_change() {
  if ! apply_runtime; then
    restore_config_from "$saved"
    apply_runtime || fail "已恢复配置文件，但运行状态未确认，请检查 PPP 和 MSS。"
    fail "应用失败，已恢复上一次配置。"
  fi
  log "已应用到后续 L2TP 会话，请重新连接客户端后测速。"
}

show_status() {
  local mtu mru clamp
  mtu="$(read_value L2TP_MTU "$DEFAULT_MTU")"
  mru="$(read_value L2TP_MRU "$DEFAULT_MRU")"
  clamp="$(read_value L2TP_MSS_CLAMP "$DEFAULT_MSS_CLAMP")"
  local override
  override="$(read_value "L2TP_${mode}_MTU" "")"
  if [[ -n "$override" ]]; then mtu="$override"; mru="$override"; fi
  echo "L2TP enabled=$enabled mode=$mode port=$port"
  show_kernel
  echo "L2TP 性能配置："
  echo "  MTU: $mtu"
  echo "  MRU: $mru"
  echo "  TCP MSS clamp: $clamp"
  if [[ -r /etc/ppp/options.xl2tpd ]]; then
    echo "新会话使用的 PPP 配置："
    grep -E '^(mtu|mru) ' /etc/ppp/options.xl2tpd || true
  else
    echo "当前 PPP 配置文件不存在。"
  fi
  if command -v ip >/dev/null 2>&1; then
    echo "PPP 网络接口及收发统计："
    ppp_ifaces="$(ip -o link show 2>/dev/null | awk -F': ' '$2 ~ /^ppp[0-9]+/ {print $2}' || :)"
    if [[ -n "$ppp_ifaces" ]]; then
      while IFS= read -r iface; do
        ip -s link show dev "$iface" 2>/dev/null || true
      done <<< "$ppp_ifaces"
    else
      echo "  未发现 PPP 接口或无权读取。"
    fi
    wan_if="$(ip -4 route show default 2>/dev/null | awk 'NR==1 {for (i=1;i<=NF;i++) if ($i=="dev") {print $(i+1); exit}}' || :)"
    if [[ -n "$wan_if" ]] && command -v ethtool >/dev/null 2>&1; then
      echo "公网网卡 offload 状态（只检测，不修改）："
      ethtool -k "$wan_if" 2>/dev/null | grep -E 'tcp-segmentation-offload|generic-segmentation-offload|generic-receive-offload|large-receive-offload' || true
    fi
  fi
  show_mss
  echo "xl2tpd UDP 套接字丢包累计值（未列出表示无法读取）"
  snapshot | awk '/^xl2tpd/'
  if command -v ss >/dev/null && (( port > 0 )); then
    ss -Huanmp "sport = :$port" 2>/dev/null |
      awk '/xl2tpd/{found=1} /skmem:/ {if(found) print substr($0,index($0,"skmem:")); found=0}' || :
  fi
  if command -v nstat >/dev/null 2>&1; then
    echo "系统 TCP 重传 / UDP 接收缓冲统计（全机统计）："
    nstat -az 2>/dev/null | awk '/TcpRetransSegs|UdpRcvbufErrors|UdpSndbufErrors|IpReasmFails|IpFragFails/ {print "  " $0}' || true
  fi
  if command -v sysctl >/dev/null 2>&1; then
    for key in net.netfilter.nf_conntrack_count net.netfilter.nf_conntrack_max; do
      value="$(sysctl -n "$key" 2>/dev/null || true)"
      [[ -n "$value" ]] && echo "  $key=$value"
    done
  fi
  if [[ -r /proc/cpuinfo ]] && grep -m1 '^flags' /proc/cpuinfo | grep -qw aes; then
    echo "CPU AES 指令集：可用（是否由内核 IPsec 路径使用仍需结合运行状态确认）。"
  else
    echo "CPU AES 指令集：未检测到或当前架构未以 x86 flags 暴露。"
  fi
  if [[ -r /proc/crypto ]]; then
    echo "内核 AES 实现（仅列出可用实现，不代表当前连接实际选用）："
    awk 'BEGIN { RS=""; FS="\n" } /name *: (aes|gcm\(aes\))/ { for (i=1;i<=NF;i++) if ($i ~ /^(name|driver|priority|module) *:/) print "  " $i }' /proc/crypto | head -n 24 || true
  fi
}

case "${1:-status}" in
  status)
    show_status
    ;;
  diagnose)
    show_status
    measure "${2:-30}"
    ;;
  activate-kernel)
    lock_profile
    # xl2tpd probes kernel support only at startup. Do not disconnect users.
    if pgrep -x pppd >/dev/null || [[ $? != 1 ]]; then
      fail "检测到 PPP 会话或无法确认空闲，请在无连接时执行。"
    fi
    [[ -d /sys/module/l2tp_ppp ]] || modprobe l2tp_ppp || modprobe pppol2tp || fail "内核未提供 PPPoL2TP 模块。"
    systemctl restart xl2tpd
    systemctl is-active --quiet xl2tpd || fail "请检查 xl2tpd 服务。"
    show_kernel
    ;;
  tune-buffer)
    require_root
    "$APP" l2tp-buffer
    ;;
  set-mtu)
    lock_profile
    [[ $# -eq 2 && $2 =~ ^[0-9]{4}$ ]] && (( 10#$2 >= 1200 && 10#$2 <= 1400 )) || fail "MTU 必须在 1200-1400 之间。"
    backup_config
    write_override "$2"
    verify_change
    ;;
  apply)
    lock_profile
    apply_runtime || fail "应用失败，请检查 PPP 和 MSS 状态。"
    ;;
  backup)
    require_root
    backup_config
    ;;
  rollback)
    lock_profile
    mkdir -p "$BACKUP_DIR"
    latest="$(find "$BACKUP_DIR" -maxdepth 1 -type f -name 'vpn-ui-l2tp-performance.env.*.bak' | sort | tail -n 1)"
    [[ -n "$latest" ]] || fail "无历史备份，保持原配置。"
    backup_config
    restore_config_from "$latest"
    verify_change
    ;;
  -h|--help|help)
    cat <<HELP
VPN-UI L2TP performance utility
  $0 status              查看配置、PPP 接口、MSS 规则和系统统计
  $0 diagnose [SECONDS]  采样 1-300 秒，默认 30 秒
  $0 activate-kernel    无 PPP 连接时让 xl2tpd 重新探测内核模块
  $0 tune-buffer         仅尝试提高有丢包记录的当前 xl2tpd UDP 接收缓冲
  $0 set-mtu VALUE       设置当前模式 MTU/MRU（1200-1400），备份后仅影响新连接
  $0 apply               重新应用当前配置
  $0 backup              手动备份当前配置
  $0 rollback            恢复最近一次变更前的配置，无备份时不更改
HELP
    ;;
  *)
    fail "未知命令：$1。使用 --help 查看用法。"
    ;;
esac
