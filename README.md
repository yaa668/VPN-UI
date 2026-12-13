# VPN-UI

VPN-UI is planned as a full-featured extension of the original [vaxilu/x-ui](https://github.com/vaxilu/x-ui) panel.

## Scope

- Preserve the complete original x-ui/Xray panel and its existing behavior.
- Add L2TP/IPsec management.
- Add IKEv2/IPsec PSK management for native mobile clients.
- Do not include PPTP or OpenVPN.
- Keep VPN account/configuration data separate from the original Xray inbound schema.

## Installation target

The release will support uploading the complete project directory to a Linux server and running:

```bash
cd /root/VPN-UI
bash install.sh
```

The installer is intended to provide interactive configuration for the panel URL path, panel port, administrator username, and administrator password. Credentials must not be hard-coded in the repository.

## Architecture

- Original x-ui/Xray application remains the panel foundation.
- strongSwan provides IPsec for L2TP and IKEv2.
- xl2tpd provides L2TP tunnelling.
- PPP provides L2TP authentication and address assignment.
- The two IPsec profiles share one managed strongSwan installation.

## Upstream and licensing

The original x-ui project is licensed under GPL-3.0. The upstream copyright and license notices must be retained, and distribution must comply with GPL-3.0.

- Upstream x-ui: https://github.com/vaxilu/x-ui
- strongSwan: https://github.com/strongswan/strongswan
- xl2tpd: https://github.com/xelerance/xl2tpd
- PPP: https://github.com/ppp-project/ppp

## Development status

The repository is being initialized from the upstream x-ui baseline. VPN modules, installer, and regression tests are to be added on a dedicated feature branch. No production release is implied until build, installation, and real client-connection tests pass.
