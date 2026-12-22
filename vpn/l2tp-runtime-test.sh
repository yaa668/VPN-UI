#!/usr/bin/env bash
set -Eeuo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export VPN_UI_FIREWALL_CONFIG="$tmp/firewall.env" VPN_UI_L2TP_PERFORMANCE_CONFIG="$tmp/profile"
export VPN_UI_L2TP_PERFORMANCE_BACKUP_DIR="$tmp/backups"
export IP="$tmp/ip" SYSCTL="$tmp/sysctl" IPTABLES="$tmp/iptables" LOGFILE="$tmp/log"
printf 'L2TP_ENABLED=true\nL2TP_IPSEC_ENABLED=false\nL2TP_PORT=1701\n' >"$VPN_UI_FIREWALL_CONFIG"
printf '#!/bin/bash\necho "default dev eth0"\n' >"$IP"
printf '#!/bin/bash\necho "sysctl $*" >>"$LOGFILE"\n' >"$SYSCTL"
cat >"$IPTABLES" <<'STUB'
#!/bin/bash
echo "$*" >>"$LOGFILE"
[[ " $* " != *' -C '* ]] || exit 1
[[ "${UNSUPPORTED:-}" != yes || " $* " != *' -j TCPMSS '* ]] || exit 1
STUB
chmod 700 "$IP" "$SYSCTL" "$IPTABLES"
for b in 'true' ON 1 yes off FALSE 0 no; do
  printf ' L2TP_MSS_CLAMP = %s \r\n' "$b" >"$VPN_UI_L2TP_PERFORMANCE_CONFIG"
  : >"$LOGFILE"
  bash firewall.sh --mss-only
  case "$b" in
    true|ON|1|yes) [[ "$(grep -c -- '-j TCPMSS' "$LOGFILE")" == 2 ]] ;;
    *) if grep -q -- '-j TCPMSS' "$LOGFILE"; then exit 1; fi ;;
  esac
  if grep -v '^-w 2 -t mangle ' "$LOGFILE"; then exit 1; fi
done
printf 'L2TP_MSS_CLAMP=true\n' >"$VPN_UI_L2TP_PERFORMANCE_CONFIG"
if UNSUPPORTED=yes bash firewall.sh --mss-only; then exit 1; fi
UNSUPPORTED=yes bash firewall.sh
if grep -Eq 'net.core|udp_rmem|udp_wmem' "$LOGFILE"; then exit 1; fi
printf 'L2TP_MSS_CLAMP=bad\n' >"$VPN_UI_L2TP_PERFORMANCE_CONFIG"
if bash firewall.sh --mss-only; then exit 1; fi

# Exercise profile operations in isolation without calling the panel or systemd.
sed '/^case "${1:-status}"/,$d' l2tp-performance.sh >"$tmp/helpers"
cp l2tp-diagnose.sh "$tmp/"
source "$tmp/helpers"
printf 'L2TP_MSS_CLAMP=off\nL2TP_IPSEC_MTU=1280\nL2TP_MTU=1360\n' >"$CONFIG_FILE"
cp "$CONFIG_FILE" "$tmp/before"
backup_config
write_override 1400
[[ $(read_value L2TP_PLAIN_MTU '') == 1400 ]]
[[ $(read_value L2TP_IPSEC_MTU '') == 1280 ]]
[[ $(read_value L2TP_MSS_CLAMP '') == off ]]
apply_runtime() { cmp -s "$tmp/before" "$CONFIG_FILE"; }
if (verify_change); then exit 1; fi
cmp "$tmp/before" "$CONFIG_FILE"
printf 'L2TP_ENABLED=true\nL2TP_IPSEC_ENABLED=true\nL2TP_PORT=1777\n' >"$VPN_UI_FIREWALL_CONFIG"
read_mode
[[ $mode == IPSEC && $port == 1777 ]]
write_override 1320
[[ $(read_value L2TP_IPSEC_MTU '') == 1320 ]]
restore_config_from "$saved"
cmp "$tmp/before" "$CONFIG_FILE"
snapshot() {
  if [[ -f "$tmp/sample" ]]; then
    printf 'cpu0 200 50 7 0\nppp0.rx_bytes 1000000\nxl2tpd.socket.25.drops 7\n'
  else
    touch "$tmp/sample"
    printf 'cpu0 100 30 2 0\nppp0.rx_bytes 0\nxl2tpd.socket.25.drops 5\n'
  fi
}
sleep() { :; }
result="$(measure 1)"
grep -Fq 'ppp0.rx_bytes 8.00 Mbps' <<<"$result"
grep -Fq 'xl2tpd.socket.25.drops +2' <<<"$result"
grep -Fq 'cpu0 80.0%' <<<"$result"
echo 'L2TP runtime regression tests passed'
