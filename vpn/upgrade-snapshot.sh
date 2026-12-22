#!/usr/bin/env bash
# Private program backup. Keep the database and credentials outside the
# restore set so that rolling back never rewinds live traffic or users.
set -Eeuo pipefail
umask 077
root=/usr/local/x-ui
files=(/usr/bin/x-ui /etc/systemd/system/x-ui.service /etc/systemd/system/vpn-ui-firewall.service /etc/sysctl.d/99-vpn-ui.conf)
units=(x-ui.service vpn-ui-firewall.service)
[[ $EUID == 0 ]] || exit 1
if [[ ${1:-} == snapshot ]]; then
  mkdir -p /root/vpn-ui-backups
  backup=$(mktemp -d /root/vpn-ui-backups/lite-XXXXXXXX)
  cp -a "$root" "$backup/program"
  for file in "${files[@]}"; do
    if [[ -e "$file" || -L "$file" ]]; then cp -a "$file" "$backup/${file##*/}"; fi
  done
  for unit in "${units[@]}"; do
    if systemctl is-enabled --quiet "$unit" >/dev/null; then touch "$backup/$unit.enabled"; fi
    if systemctl is-active --quiet "$unit" >/dev/null; then touch "$backup/$unit.active"; fi
  done
  install -m 0700 "$0" "$backup/restore.sh"
  echo "$backup"
  exit 0
fi
backup=$(cd "$(dirname "$0")" && pwd -P)
[[ $backup == /root/vpn-ui-backups/lite-* && -x "$backup/program/x-ui" ]] || exit 1
if [[ ${1:-} != auto ]]; then
  exec 9>/run/vpn-ui-install.lock
  flock -n 9 || { echo "正在升级，请稍后再回滚。" >&2; exit 1; }
fi
# Stage before stopping the live instance. Keep the snapshot reusable.
stage=$(mktemp -d "${root}.restore-XXXXXXXX")
cp -a "$backup/program" "$stage/old"
systemctl stop x-ui.service
systemctl stop vpn-ui-firewall.service || true
for unit in "${units[@]}"; do systemctl disable "$unit" || true; done
mv "$root" "$stage/current"
if ! mv "$stage/old" "$root"; then
  mv "$stage/current" "$root"
  exit 1
fi
for file in "${files[@]}"; do
  saved="$backup/${file##*/}"
  if [[ -e "$saved" || -L "$saved" ]]; then
    cp -a --remove-destination "$saved" "$file"
  else
    rm -f -- "$file"
  fi
done
# Older firewall scripts do not know the new SYN-only jump.
if [[ -f "$root/vpn/firewall.sh" ]] && ! grep -q 'local syn=' "$root/vpn/firewall.sh"; then
  iptables -w 2 -t mangle -D FORWARD -p tcp --tcp-flags SYN,RST SYN -j VPN-UI-L2TP-MSS 2>/dev/null || true
fi
systemctl daemon-reload
for unit in vpn-ui-firewall.service x-ui.service; do
  systemctl reset-failed "$unit" 2>/dev/null || true
  if [[ -f "$backup/$unit.enabled" ]]; then systemctl enable "$unit"; fi
  if [[ -f "$backup/$unit.active" ]]; then systemctl start "$unit"; fi
done
rm -rf -- "$stage"
echo "已恢复升级前的程序与服务文件，保留当前数据库和密钥。"
