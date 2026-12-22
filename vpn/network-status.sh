#!/usr/bin/env bash
# Manual, local, read-only snapshot. No peer IPs, configuration or credentials.
set -uo pipefail
export LC_ALL=C
printf '=== 主机时间及负载 ===\n'
date -Is
uptime
free -m
vmstat 1 3
printf '\n=== 服务内存、CPU、线程数及重启次数 ===\n'
ps -eo comm:20,pid,pcpu,rss,nlwp --sort=-pcpu | head -n 15
for unit in x-ui vpn-ui-firewall xl2tpd ipsec; do
  systemctl show "$unit.service" -p Id -p ActiveState -p NRestarts -p TasksCurrent -p MemoryCurrent
done
printf '\n=== 连接跟踪总量和上限 ===\n'
for key in nf_conntrack_count nf_conntrack_max; do
  file="/proc/sys/net/netfilter/$key"
  if [[ -r $file ]]; then printf '%s %s\n' "$key" "$(<"$file")"; fi
done
printf '\n=== 默认网卡累计收发与丢包、队列积压 ===\n'
nic=$(ip -4 route show default | awk 'NR==1 {for(i=1;i<NF;i++) if($i=="dev") print $(i+1)}')
if [[ $nic =~ ^[a-zA-Z0-9_:.@-]+$ && -d /sys/class/net/$nic/statistics ]]; then
  echo "$nic"
  for key in rx_bytes rx_packets rx_dropped rx_errors tx_bytes tx_packets tx_dropped tx_errors; do
    printf '%s %s\n' "$key" "$(</sys/class/net/"$nic"/statistics/"$key")"
  done
  tc -s qdisc show dev "$nic"
fi
printf '\n=== 协议栈累计重传和接收错误 ===\n'
nstat -asz TcpRetransSegs TcpExtListenDrops TcpExtTCPBacklogDrop UdpInErrors UdpRcvbufErrors UdpSndbufErrors
printf '\n=== 各 CPU 网络软中断累计处理、丢弃和预算耗尽次数（十六进制） ===\n'
cut -d' ' -f1-3 /proc/net/softnet_stat
