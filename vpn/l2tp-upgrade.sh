#!/usr/bin/env bash
# Called by quick-install.sh after verifying and unpacking a release.
set -Eeuo pipefail
umask 077
fail(){ echo "L2TP upgrade: $*" >&2; exit 1; }
[[ $EUID -eq 0 ]] || fail "需要 root 权限"
base=/usr/local/x-ui
profile=/etc/x-ui/vpn-ui-l2tp-performance.env
package=$(cd "$(dirname "$0")/.." && pwd)
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) fail "不支持的 CPU 架构" ;;
esac
app="$package/dist/linux-$arch/x-ui"
[[ -x "$app" && -x "$base/x-ui" && -f /etc/x-ui/x-ui.db && -d "$base/source/vpn" ]] ||
  fail "需要已安装的完整 VPN-UI 和预编译升级包"
[[ -e "$base/vpn/l2tp-performance.sh" && -e "$base/source/xray/online.go" ]] ||
  fail "需要已包含多协议在线统计的版本"
systemctl is-active --quiet x-ui || fail "面板未运行，请先检查 x-ui"
exec 9>/run/vpn-ui-l2tp.lock
flock -n 9 || fail "已有 L2TP 调整在运行"
"$app" -v
for file in firewall.sh l2tp-performance.sh l2tp-diagnose.sh; do
  bash -n "$package/vpn/$file"
done
mkdir -p /root/vpn-ui-backups
backup=$(mktemp -d /root/vpn-ui-backups/l2tp-upgrade-XXXXXXXX)
echo "升级备份 $backup"
cp -a "$base/x-ui" "$base/vpn" "$backup/"
cp -a "$base/source/vpn" "$backup/source-vpn"
cp -a "$base/source/main.go" "$backup/"
if [[ -e "$profile" ]]; then cp -a "$profile" "$backup/profile"; fi
if [[ -e "$base/source/dist/linux-$arch/x-ui" ]]; then
  cp -a "$base/source/dist/linux-$arch/x-ui" "$backup/source-app"
fi
cat >"$backup/restore.sh" <<'RESTORE'
#!/usr/bin/env bash
set -Eeuo pipefail
cd "$(dirname "$0")"
base=/usr/local/x-ui
profile=/etc/x-ui/vpn-ui-l2tp-performance.env
systemctl stop x-ui
install -m 0755 x-ui "$base/x-ui"
cp -a vpn/. "$base/vpn/"
cp -a source-vpn/. "$base/source/vpn/"
cp -a main.go "$base/source/main.go"
for f in l2tp-diagnose.sh l2tp-runtime-test.sh l2tp-upgrade.sh l2tp_buffer_linux.go l2tp_buffer_other.go l2tp_buffer_linux_test.go; do
  if [[ ! -e "source-vpn/$f" ]]; then rm -f -- "$base/source/vpn/$f"; fi
  if [[ ! -e "vpn/$f" ]]; then rm -f -- "$base/vpn/$f"; fi
done
if [[ -f source-app ]]; then
  case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; *) arch=arm64 ;; esac
  install -m 0755 source-app "$base/source/dist/linux-$arch/x-ui"
fi
if [[ -e profile ]]; then cp -a profile "$profile"; else rm -f -- "$profile"; fi
systemctl start x-ui
systemctl restart vpn-ui-firewall.service
echo "已恢复升级前的程序和性能配置。"
RESTORE
chmod 700 "$backup/restore.sh"
echo "版本回滚命令：bash $backup/restore.sh"
recover() {
  trap - ERR INT TERM
  echo "安装异常，正在恢复旧版" >&2
  bash "$backup/restore.sh"
  exit 1
}
trap recover ERR INT TERM
systemctl stop x-ui
cp -a /etc/x-ui/x-ui.db "$backup/x-ui.db"
install -m 0755 "$app" "$base/x-ui"
for file in firewall.sh l2tp-performance.sh l2tp-diagnose.sh; do
  install -m 0755 "$package/vpn/$file" "$base/vpn/$file"
done
cp -a "$package/vpn/." "$base/source/vpn/"
cp -a "$package/main.go" "$base/source/main.go"
if [[ -f "$backup/source-app" ]]; then
  install -m 0755 "$app" "$base/source/dist/linux-$arch/x-ui"
fi
systemctl start x-ui
sleep 3
systemctl is-active --quiet x-ui
if grep -qx 'L2TP_ENABLED=true' /etc/x-ui/vpn-ui-firewall.env 2>/dev/null; then
  for ((attempt=0; attempt<20; attempt++)); do
    if grep -qx novj /etc/ppp/options.xl2tpd 2>/dev/null && systemctl is-active --quiet xl2tpd; then
      break
    fi
    sleep 1
  done
  grep -qx novj /etc/ppp/options.xl2tpd
  systemctl is-active --quiet xl2tpd
  "$base/x-ui" l2tp-options
  bash "$base/vpn/firewall.sh" --mss-only
fi
trap - ERR INT TERM
echo "L2TP 专项升级完成，未替换 Xray 或 Geo 数据。"
echo "测速诊断：bash /usr/local/x-ui/vpn/l2tp-performance.sh diagnose 30"
