#!/usr/bin/env bash
set -euo pipefail

IPTABLES="${IPTABLES:-iptables}"
command -v "$IPTABLES" >/dev/null 2>&1 || { echo "iptables is not installed" >&2; exit 1; }
WAN_IF="$(ip -4 route show default 2>/dev/null | awk 'NR==1 {print $5}')"
if [[ -z "$WAN_IF" ]]; then
  echo "Cannot determine the default IPv4 interface" >&2
  exit 1
fi

IPSEC_ENABLED="false"
L2TP_PORT="0"
CONFIG_FILE="/etc/x-ui/vpn-ui-firewall.env"
if [[ -r "$CONFIG_FILE" ]]; then
  while IFS='=' read -r key value; do
    case "$key" in
      IPSEC_ENABLED) [[ "$value" == "true" ]] && IPSEC_ENABLED="true" || IPSEC_ENABLED="false" ;;
      L2TP_PORT) [[ "$value" =~ ^[0-9]{1,5}$ ]] && L2TP_PORT="$value" || L2TP_PORT="0" ;;
    esac
  done < "$CONFIG_FILE"
fi
if (( L2TP_PORT < 0 || L2TP_PORT > 65535 )); then
  echo "Invalid L2TP UDP port in $CONFIG_FILE" >&2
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

# Isolate rules owned by VPN-UI. Flush and rebuild this chain on every apply so
# changing or deleting an inbound removes its previous UDP port rule.
"$IPTABLES" -N VPN-UI-INPUT 2>/dev/null || true
if ! "$IPTABLES" -C INPUT -j VPN-UI-INPUT 2>/dev/null; then
  "$IPTABLES" -I INPUT 1 -j VPN-UI-INPUT
fi
"$IPTABLES" -F VPN-UI-INPUT
if [[ "$IPSEC_ENABLED" == "true" ]]; then
  # IKE negotiation and NAT-T (UDP 500/4500).
  "$IPTABLES" -A VPN-UI-INPUT -p udp --dport 500 -j ACCEPT
  "$IPTABLES" -A VPN-UI-INPUT -p udp --dport 4500 -j ACCEPT
  # Permit native ESP when the client/server path does not require NAT-T.
  "$IPTABLES" -A VPN-UI-INPUT -p esp -j ACCEPT
fi
if (( L2TP_PORT > 0 )); then
  "$IPTABLES" -A VPN-UI-INPUT -p udp --dport "$L2TP_PORT" -j ACCEPT
fi

sysctl -q -w net.ipv4.ip_forward=1
