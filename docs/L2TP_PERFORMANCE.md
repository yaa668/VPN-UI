# L2TP performance tuning

This feature tunes only the L2TP/PPP forwarding path. It does not change IKEv2
credentials, proposals, ports, address pools, database records, panel settings,
or the existing inbound workflow.

## Defaults and scope

- MTU/MRU default to 1360 on a new installation or when the installer creates
  the first performance profile.
- Supported MTU and MRU range: 1200-1400.
- TCP MSS clamping is enabled only for packets entering/leaving the L2TP PPP
  interfaces and the L2TP client subnet (10.10.0.0/24).
- Socket-buffer and network-backlog values are applied only while L2TP is
  enabled. They cap buffer sizes; they do not pre-allocate the maximum memory.
- No IPsec encryption, authentication, NIC offload, or IKEv2 settings are
  weakened or changed.

The persistent profile is /etc/x-ui/vpn-ui-l2tp-performance.env:

    L2TP_MTU=1360
    L2TP_MRU=1360
    L2TP_MSS_CLAMP=true

An existing profile is preserved by upgrades. The panel reads the profile each
time it applies L2TP configuration, so a panel restart cannot silently replace
the selected MTU/MRU with the legacy hard-coded values.

## Status and changes

Run as root:

    bash /usr/local/x-ui/vpn/l2tp-performance.sh status
    bash /usr/local/x-ui/vpn/l2tp-performance.sh set-mtu 1360
    bash /usr/local/x-ui/vpn/l2tp-performance.sh set-mtu 1280
    bash /usr/local/x-ui/vpn/l2tp-performance.sh rollback

set-mtu backs up the previous profile, sets MTU and MRU to the same value,
then restarts VPN-UI and its managed firewall service. Reconnect the Android
client after changing the value. rollback restores the most recent saved
profile; if no backup exists, it uses the conservative 1280/1280 profile and
disables MSS clamping.

The firewall script owns only VPN-UI-L2TP-MSS in the mangle table. It does not
flush the global mangle table or alter administrator-owned chains. Disabling
L2TP removes the managed jump and clears only that dedicated chain.

## Recommended validation

1. Record a baseline before changing MTU: same server, client, test destination,
   time window, and test method.
2. Compare 1280 and 1360 after reconnecting the client. Try 1400 only if the
   path supports it and the lower setting is stable.
3. Check both upload and download, DNS resolution, packet loss, and TCP
   retransmissions. A larger MTU is not automatically faster if it causes
   fragmentation or black-hole PMTU behavior.
4. Use status to inspect the active PPP MTU/MRU, the MSS rule counters, and
   system-wide TCP retransmission / UDP receive-buffer error counters.
5. If throughput, page loading, or stability regresses, run rollback.

A server's advertised bandwidth is not a promise of VPN throughput. Actual
results also depend on the cloud instance's CPU quota, AES acceleration,
network path, client carrier/Wi-Fi, congestion, and test endpoint. Do not
disable IPsec encryption to chase a speed result.
