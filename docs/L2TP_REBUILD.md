# L2TP / IPsec backend rebuild

## Goal

Keep the original x-ui web panel, Xray engine, inbound workflow, panel settings and database. Replace the old VPN-UI L2TP/PPP and strongSwan-specific runtime with a Libreswan + xl2tpd + PPP backend based on the mature architecture documented by [hwdsl2/setup-ipsec-vpn](https://github.com/hwdsl2/setup-ipsec-vpn).

VPN-UI does not download or execute the upstream installer at runtime. The panel owns its configuration files and account lifecycle so that its existing inbound database remains the source of truth.

## Upstream technical reference

The hwdsl2 project documents and implements:

- Libreswan as the IPsec daemon.
- xl2tpd as the L2TP network server.
- pppd for PPP negotiation and MS-CHAPv2 authentication.
- PPP DNS assignment, LCP echo monitoring, MTU/MRU settings and proxy ARP.
- IPv4 forwarding, reverse-path filtering and NAT rules for the L2TP client subnet.
- Debian 12 support.

Reference repository: https://github.com/hwdsl2/setup-ipsec-vpn

The upstream repository is licensed under Creative Commons Attribution-ShareAlike 3.0 Unported (see its LICENSE.md). VPN-UI references the documented architecture and configuration behavior; it does not vendor upstream shell scripts or copy the upstream installer.

## VPN-UI implementation choices

To preserve existing VPN-UI inbound records and avoid changing existing client address expectations, the backend retains these subnets:

| Protocol | Client subnet | Server-side PPP/IPsec range |
|---|---|---|
| L2TP | 10.10.0.0/24 | local 10.10.0.1; pool 10.10.0.10-10.10.0.200 |
| IKEv2 | 10.20.0.0/24 | pool 10.20.0.10-10.20.0.200 |

L2TP's xl2tpd listener port continues to come from the inbound record. The PPP service name is consistently l2tpd in xl2tpd and /etc/ppp/chap-secrets.

PPP options follow the upstream hwdsl2 pattern, including +mschap-v2, ipcp-accept-local, ipcp-accept-remote, noccp, auth, MTU/MRU 1280, proxyarp, LCP echo monitoring, a connection delay and DNS assignment. The old unconditional lock option is not generated.

## IPsec and IKEv2 compatibility

Libreswan replaces strongSwan as the single IPsec daemon because both services cannot independently bind the same IKE/NAT-T endpoints (UDP 500/4500). L2TP/IPsec uses a transport-mode PSK connection based on the hwdsl2 pattern.

The existing VPN-UI IKEv2 user interface uses per-inbound PSK credentials and mobile profiles with server and client identifiers. The new backend translates those identifiers into Libreswan PSK secrets. This is a VPN-UI extension; hwdsl2's default IKEv2 deployment is certificate-based, so the PSK variant must be validated against the actual Windows, Android and iOS clients before a production release.

## Firewall and routing

The firewall script uses dedicated VPN-UI-INPUT and VPN-UI-FORWARD chains. It does not flush the global INPUT or FORWARD chains and does not replace the server's default firewall policy.

The managed rules provide:

- UDP 500/4500 and ESP when an IPsec protocol is enabled.
- L2TP UDP access on the selected inbound port.
- For IPsec-protected L2TP, an IPsec-policy match and a clear-text fallback drop on the L2TP UDP port.
- PPP-to-WAN forwarding and established return traffic.
- IKEv2 subnet forwarding and policy-aware NAT.
- MASQUERADE on the currently detected default IPv4 interface.
- IPv4 forwarding and hwdsl2-style rp_filter / redirect sysctl settings.

The firewall is reapplied by a dedicated systemd oneshot service after network-online. The panel reports the actual PPP interfaces, WAN interface, IP forwarding state, NAT rules and forwarding-chain presence separately from daemon status.

## Configuration validation

Before restarting services, VPN-UI validates:

1. Libreswan configuration using ipsec addconn --checkconfig.
2. PPP options using pppd dryrun file /etc/ppp/options.xl2tpd.
3. The actual service state after applying the configuration.

A running xl2tpd or Libreswan daemon alone is not treated as proof that a client has Internet access. A live PPP interface, forwarding/NAT rules, DNS resolution and an end-to-end client traffic test are separate acceptance requirements.

## Migration and rollback

The installer backs up existing IPsec configuration files before removing strongSwan daemon packages and installing Libreswan. The x-ui database and VPN credential encryption key are retained. The previous IPsec configuration backup is kept under /root/vpn-ui-backups/.

Do not run the upstream hwdsl2 uninstall script on a VPN-UI server. It removes global IPsec, xl2tpd and PPP configuration and is not aware of VPN-UI's database or managed firewall chains.

The production server must be backed up before installing this branch. This branch is a development candidate until its GitHub Actions build and real Debian 12 client-connectivity tests pass.
