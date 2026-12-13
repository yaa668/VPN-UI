# VPN-UI

VPN-UI is an extension of the original [vaxilu/x-ui](https://github.com/vaxilu/x-ui) panel. The original x-ui/Xray panel and its existing inbound-management workflow are retained as the base; VPN functions are added as a separate module.

## Supported protocols

### Original x-ui / Xray protocols

The upstream x-ui code, web assets, database models, controllers, settings and GPL-3.0 license are retained.

### Added VPN protocols

- **L2TP/IPsec** — strongSwan + xl2tpd + PPP.
- **IKEv2/IPSec PSK** — strongSwan; intended for native iOS and Android VPN profiles.

PPTP and OpenVPN are deliberately not included.

## Installation

Upload the complete repository source directory to an Ubuntu/Debian server, then run as root:

```bash
cd /root/VPN-UI
bash install.sh
```

The first-run installer asks for the panel port, URL base path, administrator username and password. It builds the panel from source, fetches the architecture-matched Xray runtime assets from the pinned upstream x-ui 0.3.2 release, installs VPN dependencies and configures systemd.

See [docs/INSTALL.md](docs/INSTALL.md) for upload, non-interactive install, upgrade, backup and uninstall instructions.

## Panel settings

The original x-ui settings page supports changing the panel URL base path, listening port, TLS certificate and administrator credentials. The installer also accepts:

```bash
bash install.sh --port 2053 --base-path /my-panel/ --username vpnadmin --password 'REPLACE_WITH_A_STRONG_PASSWORD'
```

The path is a URL prefix, not an authentication substitute. The panel still requires a username and password.

## VPN architecture

- strongSwan is shared by L2TP/IPsec and IKEv2/IPSec PSK.
- xl2tpd and PPP provide the L2TP tunnel and user authentication.
- VPN account and credential records are stored in separate database tables.
- VPN credentials are encrypted at rest using a dedicated 32-byte key file at `/etc/x-ui/vpn-credentials.key` with mode `0600`; include `/etc/x-ui` in backups.
- The installer preserves an existing x-ui database and backs it up before upgrade.

## Development branches

- `main`: stable branch; not overwritten during feature development.
- `x-ui-baseline`: imported upstream x-ui source baseline.
- `feature/l2tp-ikev2`: active implementation branch.

## Validation status

GitHub Actions runs Go formatting, tests, build and shell syntax checks. A successful CI build does not replace real server deployment and mobile-device connection tests. Per-user traffic accounting and live-session correlation remain validation work and must not be treated as production-complete until measured on a test server.

## Upstream and license

- Original panel: https://github.com/vaxilu/x-ui
- strongSwan: https://github.com/strongswan/strongswan
- xl2tpd: https://github.com/xelerance/xl2tpd
- PPP: https://github.com/ppp-project/ppp

The original x-ui GPL-3.0 license and copyright notices are retained. Distribution of modified builds must comply with GPL-3.0.
