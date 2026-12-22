#!/usr/bin/env bash
set -Eeuo pipefail

IPTABLES="${IPTABLES:-iptables}"
IP="${IP:-ip}"
SYSCTL="${SYSCTL:-sysctl}"
command -v "$IPTABLES" >/dev/null 2>&1 || { echo "iptables is not installed" >&2; exit 1; }
command -v "$IP" >/dev/null 2>&1 || { echo "iproute2 is not installed" >&2; exit 1; }
command -v "$SYSCTL" >/dev/null 2>&1 || { echo "sysctl is not installed" >&2; exit 1; }

# DHCP can finish after network-online.target. Bound the boot wait.
attempts=1
if [[ "${1:-}" == "--boot" ]]; then attempts=12; fi
for ((i=0; i<attempts; i++)); do
  WAN_IF="$("$IP" -4 route show default 2>/dev/null | awk 'NR==1 {for (i=1;i<=NF;i++) if ($i=="dev") {print $(i+1); exit}}')" || WAN_IF=""
  if [[ -n "$WAN_IF" ]]; then break; fi
  if (( i+1 < attempts )); then sleep 1; fi
done
if [[ -z "$WAN_IF" ]]; then
  echo "Cannot determine the default IPv4 interface" >&2
  exit 1
fi

IPSEC_ENABLED="false"
IKEV2_ENABLED="false"
IKEV2_CUSTOM_PORT="500"
L2TP_ENABLED="false"
L2TP_IPSEC_ENABLED="false"
L2TP_PORT="0"
L2TP_MSS_CLAMP="true"
MSS_ONLY=false
if [[ "${1:-}" == "--mss-only" ]]; then MSS_ONLY=true; fi
CONFIG_FILE="${VPN_UI_FIREWALL_CONFIG:-/etc/x-ui/vpn-ui-firewall.env}"

if [[ -r "$CONFIG_FILE" ]]; then
  while IFS='=' read -r key value; do
    case "$key" in
      IPSEC_ENABLED) [[ "$value" == "true" ]] && IPSEC_ENABLED="true" || IPSEC_ENABLED="false" ;;
      IKEV2_ENABLED) [[ "$value" == "true" ]] && IKEV2_ENABLED="true" || IKEV2_ENABLED="false" ;;
      IKEV2_CUSTOM_PORT) [[ "$value" =~ ^[0-9]{1,5}$ ]] && IKEV2_CUSTOM_PORT="$value" || IKEV2_CUSTOM_PORT="500" ;;
      L2TP_ENABLED) [[ "$value" == "true" ]] && L2TP_ENABLED="true" || L2TP_ENABLED="false" ;;
      L2TP_IPSEC_ENABLED) [[ "$value" == "true" ]] && L2TP_IPSEC_ENABLED="true" || L2TP_IPSEC_ENABLED="false" ;;
      L2TP_PORT) [[ "$value" =~ ^[0-9]{1,5}$ ]] && L2TP_PORT="$value" || L2TP_PORT="0" ;;
    esac
  done < "$CONFIG_FILE"
fi

L2TP_PERFORMANCE_CONFIG="${VPN_UI_L2TP_PERFORMANCE_CONFIG:-/etc/x-ui/vpn-ui-l2tp-performance.env}"
if [[ -r "$L2TP_PERFORMANCE_CONFIG" ]]; then
  # Keep whitespace, case, CRLF and boolean semantics aligned with Go.
  L2TP_MSS_CLAMP="$(awk -F= '
    { gsub(/^[[:space:]]+|[[:space:]]+$/, "", $1) }
    $1=="L2TP_MSS_CLAMP" {
      if (seen++ || NF!=2) exit 2
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", $2)
      val=tolower($2)
      if (val ~ /^(false|0|no|off)$/) disabled=1
      else if (val !~ /^(true|1|yes|on)$/) exit 2
    }
    END {print (disabled ? "false" : "true")}
  ' "$L2TP_PERFORMANCE_CONFIG")" || {
    echo "Invalid L2TP_MSS_CLAMP in $L2TP_PERFORMANCE_CONFIG" >&2
    if "$MSS_ONLY"; then exit 1; fi
    L2TP_MSS_CLAMP=true
  }
fi

if (( L2TP_PORT < 0 || L2TP_PORT > 65535 )); then
  echo "Invalid L2TP UDP port in $CONFIG_FILE" >&2
  exit 1
fi

if (( IKEV2_CUSTOM_PORT < 0 || IKEV2_CUSTOM_PORT > 65535 )); then
  echo "Invalid IKEv2 custom UDP port in $CONFIG_FILE" >&2
  exit 1
fi
if (( IKEV2_CUSTOM_PORT == 4500 )); then
  echo "UDP 4500 is reserved for IKEv2 NAT-T and cannot be a custom IKE port" >&2
  exit 1
fi

ensure_jump() {
  local parent="$1"
  local chain="$2"
  "$IPTABLES" -w 2 -N "$chain" 2>/dev/null || true
  "$IPTABLES" -w 2 -C "$parent" -j "$chain" 2>/dev/null || "$IPTABLES" -w 2 -I "$parent" 1 -j "$chain"
  "$IPTABLES" -w 2 -F "$chain"
}

ensure_rule() {
  local table="$1"
  local chain="$2"
  shift 2
  "$IPTABLES" -w 2 -t "$table" -C "$chain" "$@" 2>/dev/null || "$IPTABLES" -w 2 -t "$table" -A "$chain" "$@"
}

remove_rule() {
  local table="$1"
  local chain="$2"
  shift 2
  while "$IPTABLES" -w 2 -t "$table" -C "$chain" "$@" 2>/dev/null; do
    "$IPTABLES" -w 2 -t "$table" -D "$chain" "$@"
  done
}

ensure_table_jump() {
  local table="$1"
  local parent="$2"
  local chain="$3"
  "$IPTABLES" -w 2 -t "$table" -N "$chain" 2>/dev/null || true
  # Only TCP handshakes need MSS processing. Retire old unfiltered jumps.
  while "$IPTABLES" -w 2 -t "$table" -C "$parent" -j "$chain" 2>/dev/null; do
    "$IPTABLES" -w 2 -t "$table" -D "$parent" -j "$chain" || return 1
  done
  local syn=(-p tcp --tcp-flags SYN,RST SYN)
  "$IPTABLES" -w 2 -t "$table" -C "$parent" "${syn[@]}" -j "$chain" 2>/dev/null ||
    "$IPTABLES" -w 2 -t "$table" -I "$parent" 1 "${syn[@]}" -j "$chain" || return 1
  "$IPTABLES" -w 2 -t "$table" -F "$chain"
}

remove_table_jump() {
  local table="$1"
  local parent="$2"
  local chain="$3"
  local syn=(-p tcp --tcp-flags SYN,RST SYN)
  while "$IPTABLES" -w 2 -t "$table" -C "$parent" "${syn[@]}" -j "$chain" 2>/dev/null; do
    "$IPTABLES" -w 2 -t "$table" -D "$parent" "${syn[@]}" -j "$chain"
  done
  while "$IPTABLES" -w 2 -t "$table" -C "$parent" -j "$chain" 2>/dev/null; do
    "$IPTABLES" -w 2 -t "$table" -D "$parent" -j "$chain"
  done
  "$IPTABLES" -w 2 -t "$table" -F "$chain" 2>/dev/null || true
}

if ! "$MSS_ONLY"; then
# Prepare the kernel path before xl2tpd probes at boot, including on hosts
# that already expose /dev/ppp. Never force a working userspace tunnel down.
if [[ "$L2TP_ENABLED" == true && ! -d /sys/module/l2tp_ppp && "$CONFIG_FILE" == /etc/x-ui/vpn-ui-firewall.env ]]; then
  modprobe l2tp_ppp 2>/dev/null || modprobe pppol2tp 2>/dev/null ||
    echo "L2TP: check kernel support with l2tp-performance.sh status" >&2
fi

# INPUT rules are isolated from administrator-managed firewall chains.
ensure_jump INPUT VPN-UI-INPUT
if [[ "$IPSEC_ENABLED" == "true" ]]; then
  # Keep Android/native IKEv2 and NAT-T listeners available at all times.
  "$IPTABLES" -w 2 -A VPN-UI-INPUT -p udp --dport 500 -j ACCEPT
  "$IPTABLES" -w 2 -A VPN-UI-INPUT -p udp --dport 4500 -j ACCEPT
  "$IPTABLES" -w 2 -A VPN-UI-INPUT -p esp -j ACCEPT
fi
if [[ "$IKEV2_ENABLED" == "true" ]] && (( IKEV2_CUSTOM_PORT > 0 && IKEV2_CUSTOM_PORT != 500 )); then
  "$IPTABLES" -w 2 -A VPN-UI-INPUT -p udp --dport "$IKEV2_CUSTOM_PORT" -j ACCEPT
fi

if [[ "$L2TP_ENABLED" == "true" ]] && (( L2TP_PORT > 0 )); then
  if [[ "$L2TP_IPSEC_ENABLED" == "true" ]]; then
    # Accept L2TP only after IPsec policy validation; reject clear-text fallback.
    "$IPTABLES" -w 2 -A VPN-UI-INPUT -p udp --dport "$L2TP_PORT" -m policy --dir in --pol ipsec -j ACCEPT
    "$IPTABLES" -w 2 -A VPN-UI-INPUT -p udp --dport "$L2TP_PORT" -j DROP
  else
    "$IPTABLES" -w 2 -A VPN-UI-INPUT -p udp --dport "$L2TP_PORT" -j ACCEPT
  fi
fi
"$IPTABLES" -w 2 -A VPN-UI-INPUT -j RETURN

# Forwarding rules are managed in a dedicated chain. No global FORWARD policy
# or administrator-owned rules are flushed or replaced.
ensure_jump FORWARD VPN-UI-FORWARD
# Distinguish same-boot service reloads even when fresh bytes exceed the last sample.
if [[ "${1:-}" == "--boot" ]]; then
  cat /proc/sys/kernel/random/uuid > /run/vpn-ui-fw/generation
fi
"$IPTABLES" -w 2 -A VPN-UI-FORWARD -m conntrack --ctstate INVALID -j DROP

if [[ "$L2TP_ENABLED" == "true" ]]; then
  "$IPTABLES" -w 2 -A VPN-UI-FORWARD -i ppp+ -o "$WAN_IF" -s 10.10.0.0/24 -j ACCEPT
  "$IPTABLES" -w 2 -A VPN-UI-FORWARD -i "$WAN_IF" -o ppp+ -d 10.10.0.0/24 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
  "$IPTABLES" -w 2 -A VPN-UI-FORWARD -i ppp+ -o ppp+ -s 10.10.0.0/24 -d 10.10.0.0/24 -j ACCEPT
  ensure_rule nat POSTROUTING -s 10.10.0.0/24 -o "$WAN_IF" -j MASQUERADE
else
  remove_rule nat POSTROUTING -s 10.10.0.0/24 -o "$WAN_IF" -j MASQUERADE
fi

# Remove the legacy unconditional IKEv2 MASQUERADE rule from the previous
# backend before installing the policy-aware Libreswan rule.
remove_rule nat POSTROUTING -s 10.20.0.0/24 -o "$WAN_IF" -j MASQUERADE

if [[ "$IKEV2_ENABLED" == "true" ]]; then
  "$IPTABLES" -w 2 -A VPN-UI-FORWARD -i "$WAN_IF" -d 10.20.0.0/24 -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
  "$IPTABLES" -w 2 -A VPN-UI-FORWARD -s 10.20.0.0/24 -o "$WAN_IF" -j ACCEPT
  "$IPTABLES" -w 2 -A VPN-UI-FORWARD -s 10.20.0.0/24 -o ppp+ -j ACCEPT
  ensure_rule nat POSTROUTING -s 10.20.0.0/24 -o "$WAN_IF" -m policy --dir out --pol none -j MASQUERADE
else
  remove_rule nat POSTROUTING -s 10.20.0.0/24 -o "$WAN_IF" -m policy --dir out --pol none -j MASQUERADE
fi

"$IPTABLES" -w 2 -A VPN-UI-FORWARD -j RETURN

fi

# TCP MSS clamping is isolated to L2TP PPP traffic. It never matches the
# IKEv2 client subnet or administrator-managed forwarding chains.
install_l2tp_mss_rules() {
  "$IPTABLES" -w 2 -t mangle -A VPN-UI-L2TP-MSS -i ppp+ -o "$WAN_IF" -s 10.10.0.0/24 -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --clamp-mss-to-pmtu || return 1
  "$IPTABLES" -w 2 -t mangle -A VPN-UI-L2TP-MSS -i "$WAN_IF" -o ppp+ -d 10.10.0.0/24 -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --clamp-mss-to-pmtu || return 1
  "$IPTABLES" -w 2 -t mangle -A VPN-UI-L2TP-MSS -j RETURN || return 1
}

if [[ "$L2TP_ENABLED" == "true" && "$L2TP_MSS_CLAMP" == "true" ]]; then
  if ! ensure_table_jump mangle FORWARD VPN-UI-L2TP-MSS || ! install_l2tp_mss_rules; then
    # MSS clamping is an optional optimization. A kernel without TCPMSS must
    # not prevent the remaining L2TP forwarding/NAT rules from being applied.
    echo "Warning: TCPMSS target unavailable; continuing without L2TP MSS clamping." >&2
    remove_table_jump mangle FORWARD VPN-UI-L2TP-MSS
    if "$MSS_ONLY"; then exit 1; fi
  fi
else
  remove_table_jump mangle FORWARD VPN-UI-L2TP-MSS
fi

if "$MSS_ONLY"; then exit 0; fi

# Do not overwrite host socket defaults or backlog limits. The optional
# l2tp-buffer experiment is restricted to individual xl2tpd UDP sockets.
# hwdsl2's forwarding prerequisites, persisted by /etc/sysctl.d/99-vpn-ui.conf.
"$SYSCTL" -q -w net.ipv4.ip_forward=1
"$SYSCTL" -q -w net.ipv4.conf.all.rp_filter=0
"$SYSCTL" -q -w net.ipv4.conf.default.rp_filter=0
"$SYSCTL" -q -w "net.ipv4.conf.${WAN_IF}.rp_filter=0"
"$SYSCTL" -q -w net.ipv4.conf.all.accept_redirects=0
"$SYSCTL" -q -w net.ipv4.conf.default.accept_redirects=0
"$SYSCTL" -q -w net.ipv4.conf.all.send_redirects=0
"$SYSCTL" -q -w net.ipv4.conf.default.send_redirects=0
"$SYSCTL" -q -w "net.ipv4.conf.${WAN_IF}.send_redirects=0"
