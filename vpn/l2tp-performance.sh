#!/usr/bin/env bash
set -Eeuo pipefail

CONFIG_FILE="${VPN_UI_L2TP_PERFORMANCE_CONFIG:-/etc/x-ui/vpn-ui-l2tp-performance.env}"
BACKUP_DIR="${VPN_UI_L2TP_PERFORMANCE_BACKUP_DIR:-/root/vpn-ui-backups/l2tp-performance}"
DEFAULT_MTU=1360
DEFAULT_MRU=1360
DEFAULT_MSS_CLAMP=true

fail() { echo "[L2TP performance] ERROR: $*" >&2; exit 1; }
log() { echo "[L2TP performance] $*"; }
require_root() { [[ "$EUID" -eq 0 ]] || fail "请使用 root 用户运行。"; }

read_value() {
  local key="$1" fallback="$2" value=""
  if [[ -r "$CONFIG_FILE" ]]; then
    value="$(awk -F= -v key="$key" '$1 == key {gsub(/^[ \t]+|[ \t]+$/, "", $2); value=$2} END {print value}' "$CONFIG_FILE")"
  fi
  printf '%s' "${value:-$fallback}"
}

write_config() {
  local mtu="$1" mru="$2" clamp="$3" tmp
  mkdir -p "$(dirname "$CONFIG_FILE")"
  tmp="$(mktemp "${CONFIG_FILE}.tmp.XXXXXX")"
  cat >"$tmp" <<EOF
# Managed by VPN-UI. MTU/MRU range: 1200-1400.
L2TP_MTU=$mtu
L2TP_MRU=$mru
L2TP_MSS_CLAMP=$clamp
EOF
  chmod 0600 "$tmp"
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
  log "已备份原性能配置。"
}

restore_config_from() {
  local backup="$1"
  if grep -qx 'ABSENT' "$backup"; then
    rm -f "$CONFIG_FILE"
  else
    install -D -m 0600 "$backup" "$CONFIG_FILE"
  fi
}

apply_runtime() {
  command -v systemctl >/dev/null 2>&1 || fail "未找到 systemctl。"
  systemctl restart x-ui || return 1
  systemctl restart vpn-ui-firewall.service || return 1
}

show_status() {
  local mtu mru clamp
  mtu="$(read_value L2TP_MTU "$DEFAULT_MTU")"
  mru="$(read_value L2TP_MRU "$DEFAULT_MRU")"
  clamp="$(read_value L2TP_MSS_CLAMP "$DEFAULT_MSS_CLAMP")"
  echo "L2TP 性能配置："
  echo "  MTU: $mtu"
  echo "  MRU: $mru"
  echo "  TCP MSS clamp: $clamp"
  if [[ -r /etc/ppp/options.xl2tpd ]]; then
    echo "当前 PPP 生效配置："
    grep -E '^(mtu|mru) ' /etc/ppp/options.xl2tpd || true
  else
    echo "当前 PPP 配置文件不存在。"
  fi
  if command -v ip >/dev/null 2>&1; then
    echo "PPP 网络接口及收发统计："
    ppp_ifaces="$(ip -o link show 2>/dev/null | awk -F': ' '$2 ~ /^ppp[0-9]+/ {print $2}')"
    if [[ -n "$ppp_ifaces" ]]; then
      while IFS= read -r iface; do
        ip -s link show dev "$iface" 2>/dev/null || true
      done <<< "$ppp_ifaces"
    else
      echo "  当前没有已建立的 PPP 接口。"
    fi
    echo "IPsec XFRM 状态计数："
    ip -s xfrm state 2>/dev/null | awk '/^src |^proto |^mode |lifetime current:/ {print "  " $0}' | head -n 32 || true
    wan_if="$(ip -4 route show default 2>/dev/null | awk 'NR==1 {for (i=1;i<=NF;i++) if ($i=="dev") {print $(i+1); exit}}')"
    if [[ -n "$wan_if" ]] && command -v ethtool >/dev/null 2>&1; then
      echo "公网网卡 offload 状态（只检测，不修改）："
      ethtool -k "$wan_if" 2>/dev/null | grep -E 'tcp-segmentation-offload|generic-segmentation-offload|generic-receive-offload|large-receive-offload' || true
    fi
  fi
  if command -v iptables >/dev/null 2>&1; then
    echo "L2TP MSS 规则计数："
    iptables -t mangle -vnL VPN-UI-L2TP-MSS 2>/dev/null || echo "  MSS 规则尚未安装。"
  fi
  if command -v nstat >/dev/null 2>&1; then
    echo "系统 TCP 重传 / UDP 接收缓冲统计（全机统计）："
    nstat -az 2>/dev/null | awk '/TcpRetransSegs|UdpRcvbufErrors/ {print "  " $0}' || true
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
    awk 'BEGIN { RS=""; FS="\\n" } /name *: (aes|gcm\\(aes\\))/ { for (i=1;i<=NF;i++) if ($i ~ /^(name|driver|priority|module) *:/) print "  " $i }' /proc/crypto | head -n 24 || true
  fi
}

case "${1:-status}" in
  status)
    show_status
    ;;
  set-mtu)
    require_root
    [[ $# -eq 2 ]] || fail "用法：$0 set-mtu 1280|1320|1360|1400"
    MTU="$2"
    [[ "$MTU" =~ ^[0-9]+$ ]] && (( MTU >= 1200 && MTU <= 1400 )) || fail "MTU 必须在 1200-1400 之间。"
    CLAMP="$(read_value L2TP_MSS_CLAMP "$DEFAULT_MSS_CLAMP")"
    backup_config
    write_config "$MTU" "$MTU" "$CLAMP"
    if ! apply_runtime; then
      latest="$(find "$BACKUP_DIR" -maxdepth 1 -type f -name 'vpn-ui-l2tp-performance.env.*.bak' | sort | tail -n 1)"
      [[ -n "$latest" ]] && restore_config_from "$latest"
      systemctl restart x-ui 2>/dev/null || true
      systemctl restart vpn-ui-firewall.service 2>/dev/null || true
      fail "应用失败，已恢复上一次配置；请检查 journalctl -u x-ui。"
    fi
    log "已应用 MTU/MRU=$MTU。请重新连接 Android 客户端后测速。"
    ;;
  apply)
    require_root
    apply_runtime || fail "应用失败，请检查 journalctl -u x-ui 和 vpn-ui-firewall.service。"
    log "L2TP 性能配置已重新应用。"
    ;;
  backup)
    require_root
    backup_config
    ;;
  rollback)
    require_root
    mkdir -p "$BACKUP_DIR"
    latest="$(find "$BACKUP_DIR" -maxdepth 1 -type f -name 'vpn-ui-l2tp-performance.env.*.bak' | sort | tail -n 1)"
    if [[ -n "$latest" ]]; then
      restore_config_from "$latest"
      log "已恢复备份：$latest"
    else
      write_config 1280 1280 false
      log "没有历史备份，已切换到保守配置 MTU/MRU=1280 并关闭 MSS clamp。"
    fi
    apply_runtime || fail "回滚配置已写入，但服务重启失败；请检查服务日志。"
    log "回滚完成。"
    ;;
  -h|--help|help)
    cat <<HELP
VPN-UI L2TP performance utility
  $0 status              查看配置、PPP 接口、MSS 规则和系统统计
  $0 set-mtu VALUE       设置 MTU/MRU（1200-1400），自动备份并重启应用
  $0 apply               重新应用当前配置
  $0 backup              手动备份当前配置
  $0 rollback            恢复最近一次变更前的配置；无备份时恢复 1280 保守值
HELP
    ;;
  *)
    fail "未知命令：$1。使用 --help 查看用法。"
    ;;
esac
