#!/usr/bin/env bash
set -Eeuo pipefail
# Require persistent enablement, a fresh readiness marker and a live Xray
# child. A Type=simple service alone is "active" even before it binds TCP.
check_unit() {
  local state
  state=$(systemctl is-enabled "$1" 2>/dev/null) || return 1
  [[ "$state" == enabled ]] && systemctl is-active --quiet "$1"
}
ready() {
  local pid status l2tp ipsec
  [[ -s /run/vpn-ui-panel/ready ]] || return 1
  read -r pid status l2tp ipsec </run/vpn-ui-panel/ready || return 1
  [[ $pid =~ ^[1-9][0-9]*$ && $pid == "$(systemctl show -p MainPID --value x-ui.service)" ]] || return 1
  [[ $status == ok ]] || return 2
  check_unit x-ui.service && check_unit vpn-ui-firewall.service || return 1
  if [[ $l2tp == true ]]; then check_unit xl2tpd.service || return 1; fi
  if [[ $ipsec == true ]]; then check_unit ipsec.service || return 1; fi
  pgrep -P "$pid" -f '^bin/xray-linux-(amd64|arm64) -c bin/config.json$' >/dev/null || return 1
}
for ((i=0; i<90; i++)); do
  if ready; then
    sleep 2
    if ready; then exit 0; fi
  elif [[ $? == 2 ]]; then
    break
  fi
  sleep 1
done
echo "启动验证失败，请查看 journalctl -u x-ui -u vpn-ui-firewall -n 80" >&2
exit 1
