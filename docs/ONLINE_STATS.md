# Dashboard online statistics

The dashboard keeps the existing L2TP/IKEv2 counters and adds Xray inbound
protocols without changing stored client credentials or inbound database
records.

## Online users

- L2TP: active PPP interfaces in the configured client subnet.
- IKEv2: established Libreswan Child SAs.
- VMess, VLESS, Trojan and Shadowsocks: unique Xray account identities that
  transferred data during the previous 60 seconds.
- SOCKS, HTTP, Dokodemo-door and protocols without per-user inbound email
  counters: distinct active remote client IPs as an approximation.

For Xray protocols with per-user counters, stable internal email identifiers
are added only to the generated runtime config. The database settings,
passwords, UUIDs and client share links are not rewritten. User traffic
counters are enabled in the existing Xray policy levels while preserving
other policy fields.

## Online devices

Xray TCP devices are estimated from established sockets on enabled inbound
ports. UDP devices are estimated from Linux conntrack entries. Remote IPs are
deduplicated across Xray inbound ports. L2TP/IKEv2 continue using their
existing PPP-session and Child-SA counts.

This is an IP-based estimate, not a physical device identifier. Multiple
devices behind one NAT/public IP can be counted as one. A reverse proxy that
connects to Xray from loopback also hides the original client IP unless the
real source address is forwarded using a supported proxy protocol.

## Scope

No Xray authentication method, inbound port, stream setting, VPN protocol,
database schema, traffic accounting reset behavior or panel login setting is
changed. Existing inbound traffic accounting continues to use its original
resetting query; online activity uses a separate non-resetting user-stat query.
