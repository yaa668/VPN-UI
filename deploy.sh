#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALLER="$SCRIPT_DIR/install.sh"

if [[ ! -f "$INSTALLER" ]]; then
  echo "[VPN-UI ERROR] 未找到 install.sh，请确认已完整解压 vpn-ui.tar.gz。" >&2
  exit 1
fi

exec bash "$INSTALLER" "$@"
