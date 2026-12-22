#!/usr/bin/env bash
# Isolate every filesystem and service operation from the host.
set -Eeuo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp"/{run/vpn-ui-panel,bin,etc/systemd/system,etc/sysctl.d,etc/x-ui,usr/bin,usr/local/x-ui/vpn}
# Exercise the installer's non-interactive argument checks without any package operations.
{
  echo 'set -Eeuo pipefail'
  echo 'log(){ :; }; fail(){ exit 1; }'
  echo 'DB_FILE="$1/db"; UPGRADE=0; PANEL_PORT=2053; BASE_PATH=/vpn/; ADMIN_USER=smoke; ADMIN_PASS="$2"'
  sed -n '/^if \[\[ -f "$DB_FILE" && $UPGRADE -eq 1 &&/,/^exec 9>/p' install.sh | sed '$d'
} >"$tmp/preflight"
bash "$tmp/preflight" "$tmp" validpass </dev/null
if bash "$tmp/preflight" "$tmp" '' </dev/null; then exit 1; fi

export PATH="$tmp/bin:$PATH" TRACE="$tmp/log"
cat >"$tmp/bin/systemctl" <<'STUB'
#!/bin/bash
echo "$*" >>"$TRACE"
case "$1" in
  show) echo 421 ;;
  is-enabled) echo enabled ;;
  is-active) [[ "${!#}" != "${FAILED:-none}" ]] ;;
esac
STUB
cat >"$tmp/bin/pgrep" <<'STUB'
#!/bin/bash
[[ "$2" == 421 && "${XRAY:-up}" == up ]]
STUB
for stub in iptables sleep; do printf '#!/bin/bash\nexit 0\n' >"$tmp/bin/$stub"; done
chmod +x "$tmp/bin/"*
sed "s|/run/vpn-ui-panel|$tmp/run/vpn-ui-panel|g;s/i<90/i<2/" vpn/verify-startup.sh >"$tmp/verify"
marker="$tmp/run/vpn-ui-panel/ready"
echo '421 ok false false' >"$marker"
bash "$tmp/verify"
if grep -Eq 'ipsec|xl2tpd' "$TRACE"; then exit 1; fi
echo '421 ok true true' >"$marker"
bash "$tmp/verify"
grep -q 'is-active --quiet ipsec.service' "$TRACE"
grep -q 'is-active --quiet xl2tpd.service' "$TRACE"
if FAILED=ipsec.service bash "$tmp/verify" 2>/dev/null; then exit 1; fi
if XRAY=down bash "$tmp/verify" 2>/dev/null; then exit 1; fi
echo '99 ok false false' >"$marker"
if bash "$tmp/verify" 2>/dev/null; then exit 1; fi
echo '421 vpn-error true false' >"$marker"
if bash "$tmp/verify" 2>/dev/null; then exit 1; fi

# Rehearse a failed deployment using only a temporary filesystem and stubs.
sed -E "s#/(usr/local/x-ui|usr/bin/x-ui|etc/systemd/system|etc/sysctl.d|root/vpn-ui-backups|run/vpn-ui-install.lock)#$tmp/\1#g" vpn/upgrade-snapshot.sh |
  sed '/^\[\[ $EUID == 0 \]\]/d' >"$tmp/snapshot.sh"
app="$tmp/usr/local/x-ui/x-ui"
unit="$tmp/etc/systemd/system/x-ui.service"
echo old >"$app"
chmod +x "$app"
echo before >"$unit"
backup=$(bash "$tmp/snapshot.sh" snapshot)
[[ "$backup" == "$tmp/root/vpn-ui-backups/lite-"* && $(stat -c %a "$backup") == 700 ]]
echo new >"$app"
echo after >"$unit"
echo keep >"$tmp/etc/x-ui/x-ui.db"
echo 'unexpected' >"$tmp/usr/local/x-ui/stale"
mkdir -p "$tmp/work"
sed -n '/^cleanup(){/,/^trap cleanup EXIT/p' install.sh >"$tmp/onerror"
if ( export RESTORE_ON_ERROR=1 SNAPSHOT="$backup" TMP_DIR="$tmp/work"
     bash -c 'warn(){ :; }; source "$1"; exit 17' _ "$tmp/onerror" ); then
  exit 1
else
  [[ $? == 17 ]]
fi
[[ $(<"$unit") == before && $(<"$app") == old && ! -e "$tmp/usr/local/x-ui/stale" ]]
[[ $(<"$tmp/etc/x-ui/x-ui.db") == keep && ! -d "$tmp/work" ]]
grep -q '^start x-ui.service' "$TRACE"
bash "$backup/restore.sh"
[[ $(<"$app") == old && $(<"$tmp/etc/x-ui/x-ui.db") == keep ]]

# Validate startup policy and the real unit syntax on a systemd-capable host.
for unit in x-ui.service vpn/vpn-ui-firewall.service; do
  grep -qx 'Restart=on-failure' "$unit"
  grep -qx 'WantedBy=multi-user.target' "$unit"
  sed -E 's|^ExecStart=.*|ExecStart=/bin/true|' "$unit" >"$tmp/${unit##*/}"
done
if command -v systemd-analyze >/dev/null; then
  systemd-analyze verify "$tmp/"*.service
fi
echo 'VPN-UI startup and rollback tests passed'
