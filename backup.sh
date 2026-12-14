#!/usr/bin/env bash
set -Eeuo pipefail
[[ $EUID -eq 0 ]] || { echo "Run as root" >&2; exit 1; }
DEST="${1:-/root/vpn-ui-backups}"
STAMP="$(date +%Y%m%d-%H%M%S)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$DEST" "$TMP/data"
for p in /etc/x-ui /etc/ipsec.conf /etc/ipsec.secrets /etc/ipsec.d/vpn-ui.conf /etc/ipsec.d/vpn-ui.secrets /etc/xl2tpd /etc/ppp/chap-secrets /etc/ppp/options.xl2tpd /etc/sysctl.d/99-vpn-ui.conf /etc/x-ui/vpn-ui-l2tp-performance.env /usr/local/x-ui/bin; do
  [[ -e "$p" ]] || continue
  mkdir -p "$TMP/data$(dirname "$p")"
  cp -a "$p" "$TMP/data$(dirname "$p")/"
done
tar -czf "$DEST/vpn-ui-backup-$STAMP.tar.gz" -C "$TMP/data" .
chmod 0600 "$DEST/vpn-ui-backup-$STAMP.tar.gz"
echo "$DEST/vpn-ui-backup-$STAMP.tar.gz"
