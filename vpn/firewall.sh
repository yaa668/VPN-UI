#!/usr/bin/env bash
set -euo pipefail

IPTABLES="${IPTABLES:-iptables}"
command -v "$IPTABLES" >/dev/null 2>&1 || { echo "iptables is not installed" >&2; exit 1; }
WAN_IF="$(ip -4 route show default 2>/dev/null | awk 'NR==1 {print $5}')"
if [[ -z "$WAN_IF" ]]; then
  echo "Cannot determine the default IPv4 interface" >&2
  exit 1
fi

ensure_rule() {
  local table="$1"; shift
  local chain="$1"; shift
  "$IPTABLES" -t "$table" -C "$chain" "$@" 2>/dev/null || "$IPTABLES" -t "$table" -A "$chain" "$@"
}

for subnet in 10.10.0.0/24 10.20.0.0/24; do
  ensure_rule nat POSTROUTING -s "$subnet" -o "$WAN_IF" -j MASQUERADE
  ensure_rule filter FORWARD -s "$subnet" -j ACCEPT
  ensure_rule filter FORWARD -d "$subnet" -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
done

sysctl -q -w net.ipv4.ip_forward=1
