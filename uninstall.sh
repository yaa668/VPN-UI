#!/usr/bin/env bash
set -Eeuo pipefail
[[ $EUID -eq 0 ]] || { echo "Run as root" >&2; exit 1; }
PURGE=0
ASSUME_YES=0
for arg in "$@"; do
  [[ "$arg" == "--purge-data" ]] && PURGE=1
  [[ "$arg" == "--yes" ]] && ASSUME_YES=1
done
if [[ -t 0 && $ASSUME_YES -eq 0 ]]; then
  read -r -p "确定卸载 VPN-UI 面板？默认保留数据库和 VPN 配置 [y/N]: " ANSWER
  [[ "$ANSWER" =~ ^[Yy]$ ]] || exit 0
fi
systemctl stop x-ui 2>/dev/null || true
systemctl disable x-ui 2>/dev/null || true
systemctl stop vpn-ui-firewall.service 2>/dev/null || true
systemctl disable vpn-ui-firewall.service 2>/dev/null || true
rm -f /etc/systemd/system/x-ui.service /etc/systemd/system/vpn-ui-firewall.service /usr/bin/x-ui
systemctl daemon-reload
systemctl reset-failed 2>/dev/null || true
rm -rf /usr/local/x-ui
if [[ $PURGE -eq 1 ]]; then
  rm -f /etc/ipsec.d/vpn-ui.conf /etc/ipsec.d/vpn-ui.secrets
  if [[ -f /etc/ipsec.secrets ]]; then
    sed -i '/^# VPN-UI BEGIN$/,/^# VPN-UI END$/d' /etc/ipsec.secrets
  fi
  rm -f /etc/xl2tpd/xl2tpd.conf.vpn-ui.bak /etc/ppp/options.xl2tpd.vpn-ui.bak
  rm -f /etc/x-ui/x-ui.db /etc/x-ui/vpn-credentials.key
  rm -f /etc/sysctl.d/99-vpn-ui.conf
  echo "VPN-UI 程序及指定数据已删除；系统依赖包未自动卸载。"
else
  echo "VPN-UI 程序已卸载；数据库和 VPN 配置保留。"
fi
