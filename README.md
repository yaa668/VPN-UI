# VPN-UI

VPN-UI is an extension of the original [vaxilu/x-ui](https://github.com/vaxilu/x-ui) panel. The original x-ui/Xray panel and its existing inbound-management workflow are retained as the base; VPN functions are added as a separate module.

## Supported protocols

### Original x-ui / Xray protocols

The upstream x-ui code, web assets, database models, controllers, settings and GPL-3.0 license are retained.

### Added VPN protocols

- **L2TP** — xl2tpd + PPP, with optional Libreswan/IPsec. It is created, edited, enabled, disabled and deleted from the same Inbound List as Xray protocols. The UDP data port defaults to 1701 and can be changed. Plain L2TP is the default; enabling IPsec requires UDP 500/4500 and an optional per-inbound PSK.
- **IKEv2/IPSec PSK** — Libreswan; it is managed in the same Inbound List. Native clients use UDP 500 and UDP 4500 (NAT-T), so the UI displays port 500 as the primary inbound port and keeps it fixed.

The VPN protocol entries are persisted in the existing inbound table but are filtered out of the Xray JSON configuration. Their lifecycle is applied through Libreswan/xl2tpd and a dedicated VPN-UI firewall chain. Only one L2TP entry and one IKEv2 entry are supported at a time. L2TP username/password and IKEv2 username/PSK are configured directly in each inbound; VPN Protocol Management retains only server address and IKEv2 server identity settings.

PPTP and OpenVPN are deliberately not included.

## Installation

### One-line install (recommended)

Run as root on Debian 12 / Ubuntu:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh)
```

The bootstrap installer downloads the complete `VPN-UI Latest` package from GitHub Releases, verifies its SHA256 checksum, detects AMD64 / ARM64, and runs the matching prebuilt installer. No manual upload, extraction, or server-side Go compilation is required.

On first installation, follow the prompts to set the panel port, URL base path, administrator username, and password.

### One-line upgrade

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh) --upgrade
```

Upgrade uses the existing installer, backs up the current database, and preserves the existing panel settings unless explicit replacement options are supplied.

Optional first-install arguments can be passed through:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/yaa668/VPN-UI/main/quick-install.sh) --port 2053 --base-path /vpnui/ --username vpnadmin
```

For a manual source installation, upload the complete repository source directory to an Ubuntu/Debian server and run `bash install.sh` as root.

See [docs/INSTALL.md](docs/INSTALL.md) for non-interactive install, upgrade, backup and uninstall instructions. See [docs/L2TP_REBUILD.md](docs/L2TP_REBUILD.md) for the L2TP backend architecture.

## Unified inbound management

Open **Inbound List → Add Inbound** and select any original x-ui protocol, **L2TP**, or **IKEv2/IPSec PSK**. L2TP defaults to UDP 1701 and accepts a custom port. Its username and password are mandatory but have no length or character-type restrictions; IPsec is optional. IKEv2 accepts a username and per-inbound PSK, uses UDP 500 and UDP 4500 (NAT-T), and displays fixed primary port 500. Creating, editing, enabling, disabling or deleting a VPN inbound applies the system daemon configuration automatically.

L2TP custom ports must also be allowed in the cloud firewall/security group. Native mobile L2TP clients generally expect the standard UDP 1701 port; use the default when connecting with built-in mobile VPN settings.

## Panel settings

The original x-ui settings page supports changing the panel URL base path, listening port, TLS certificate and administrator credentials. The installer also accepts:

```bash
bash install.sh --port 2053 --base-path /my-panel/ --username vpnadmin --password 'REPLACE_WITH_A_STRONG_PASSWORD'
```

The path is a URL prefix, not an authentication substitute. The panel still requires a username and password.

## VPN architecture

- Libreswan is shared by L2TP/IPsec and IKEv2/IPSec PSK.
- xl2tpd and PPP provide the L2TP tunnel and user authentication.
- VPN account and credential records are stored in separate database tables.
- VPN credentials are encrypted at rest using a dedicated 32-byte key file at `/etc/x-ui/vpn-credentials.key` with mode `0600`; include `/etc/x-ui` in backups.
- The installer preserves an existing x-ui database and backs it up before upgrade.

## Development branches

- `main`: stable branch; not overwritten during feature development.
- `x-ui-baseline`: imported upstream x-ui source baseline.
- `feature/l2tp-ikev2`: previous implementation branch.
- `feature/l2tp-hwdsl2-rebuild`: Libreswan / hwdsl2-based L2TP refactor.

## Validation status

GitHub Actions runs Go formatting, tests, build and shell syntax checks. A successful CI build does not replace real server deployment and mobile-device connection tests. Per-user traffic accounting and live-session correlation remain validation work and must not be treated as production-complete until measured on a test server.

## Upstream and license

- Original panel: https://github.com/vaxilu/x-ui
- hwdsl2 reference implementation: https://github.com/hwdsl2/setup-ipsec-vpn
- Libreswan: https://github.com/libreswan/libreswan
- xl2tpd: https://github.com/xelerance/xl2tpd
- PPP: https://github.com/ppp-project/ppp

The original x-ui GPL-3.0 license and copyright notices are retained. Distribution of modified builds must comply with GPL-3.0. The hwdsl2 project is used as a technical reference; its scripts are not bundled or executed by VPN-UI.
