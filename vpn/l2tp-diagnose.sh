#!/usr/bin/env bash
# Sourced by l2tp-performance.sh. No packet payloads, peer addresses or keys.
read_mode() {
  local env_file="${VPN_UI_FIREWALL_CONFIG:-/etc/x-ui/vpn-ui-firewall.env}"
  local key val
  enabled=false
  mode=PLAIN
  port=0
  if [[ -r "$env_file" ]]; then
    while IFS='=' read -r key val || [[ -n "$key" ]]; do
      case "$key" in
        L2TP_ENABLED) [[ "$val" != true ]] || enabled=true ;;
        L2TP_IPSEC_ENABLED) [[ "$val" != true ]] || mode=IPSEC ;;
        L2TP_PORT) [[ ! "$val" =~ ^[1-9][0-9]{0,4}$ ]] || port="$val" ;;
      esac
    done <"$env_file"
  fi
}

show_kernel() {
  local pid n=0 matched=0 line
  for pid in $(pgrep -x pppd 2>/dev/null || true); do
    [[ -r "/proc/$pid/cmdline" ]] || continue
    grep -Fzxq /etc/ppp/options.xl2tpd "/proc/$pid/cmdline" 2>/dev/null || continue
    n=$((n+1))
    if grep -Eq '/pppol2tp\.so( |$)' "/proc/$pid/maps" 2>/dev/null; then
      matched=$((matched+1))
    fi
  done
  echo "L2TP pppd 进程 $n，确认加载 PPPoL2TP 内核插件 $matched，未确认 $((n-matched))"
  line="$(journalctl -b -u xl2tpd -n 300 --no-pager -o cat 2>/dev/null |
    grep -Eio 'Using l2tp kernel support|L2TP kernel support not detected|This binary does not support kernel L2TP|Not looking for kernel support' | tail -1 || :)"
  echo "xl2tpd 最近启动探测（仅供参考） ${line:-无记录}"
  if ((n > matched)); then echo "请检查 pppol2tp.so、服务日志及 CPU 占用，不能仅凭模块列表判断。"; fi
}

show_mss() {
  local rules
  if iptables -w 2 -t mangle -C FORWARD -p tcp --tcp-flags SYN,RST SYN -j VPN-UI-L2TP-MSS 2>/dev/null &&
    rules="$(iptables -t mangle -S VPN-UI-L2TP-MSS 2>/dev/null)" &&
    grep -E -- '-i ppp\+ .* -j TCPMSS --clamp-mss-to-pmtu' <<<"$rules" >/dev/null &&
    grep -E -- '-o ppp\+ .* -j TCPMSS --clamp-mss-to-pmtu' <<<"$rules" >/dev/null; then
    echo "MSS 实际状态：已连接 FORWARD，双向规则存在"
    iptables -t mangle -nvxL VPN-UI-L2TP-MSS | awk '/TCPMSS/ {print "  SYN packets", $1, $6, $7}'
  else
    echo "MSS 实际状态：未生效、规则不全或无权读取"
  fi
}

snapshot() {
  local device name f pid ref inodes="" dir
  awk '/^cpu[0-9]+ / {print $1, $2+$3+$4+$5+$6+$7+$8+$9, $5+$6, $8, $9}' /proc/stat
  awk '/^(Udp|Ip):/ {
    if ($2 !~ /^[0-9]+$/) {for(i=2;i<=NF;i++) names[$1,i]=$i}
    else for(i=2;i<=NF;i++) if(names[$1,i] ~ /^(InErrors|RcvbufErrors|SndbufErrors|ReasmFails|ReasmReqds|FragFails|FragCreates)$/)
      print substr($1,1,length($1)-1) names[$1,i], $i
  }' /proc/net/snmp
  if [[ -r /proc/net/softnet_stat ]]; then
    awk '{d+=("0x"$2)+0; t+=("0x"$3)+0} END {printf "SoftnetDrops %.0f\nSoftnetSqueeze %.0f\n",d,t}' /proc/net/softnet_stat
  fi
  while read -r device; do
    [[ "$device" =~ ^ppp[0-9]+$ ]] || continue
    dir="/sys/class/net/$device"
    for name in rx_bytes tx_bytes rx_dropped tx_dropped rx_errors tx_errors; do
      if read -r f 2>/dev/null <"$dir/statistics/$name"; then
        echo "$device.$name $f"
      fi
    done
  done < <(ip -o -4 addr show 2>/dev/null | awk '$3=="inet" && $4 ~ /^10\.10\.0\.1(\/|$)/ {print $2}')
  for pid in $(pgrep -x xl2tpd 2>/dev/null || :); do
    while read -r ref; do
      [[ "$ref" =~ ^socket:\[([0-9]+)\]$ ]] || continue
      inodes+=" ${BASH_REMATCH[1]} "
    done < <(readlink /proc/"$pid"/fd/* 2>/dev/null || :)
  done
  if [[ -n "$inodes" ]] && (( port > 0 )); then
    awk -v ids="$inodes" -v p="$port" 'NF>=13 && index(ids," "$10" ") && $2 ~ sprintf(":%04X$",p) {print "xl2tpd.socket."$10".drops",$13}' /proc/net/udp
  fi
}

measure() {
  local seconds="${1:-30}" first second
  [[ "$seconds" =~ ^[1-9][0-9]{0,2}$ ]] && (( seconds <= 300 )) || fail "采样时间 1–300 秒"
  echo "请在接下来 $seconds 秒内保持 L2TP 连接并测速。"
  first="$(snapshot)"
  sleep "$seconds"
  second="$(snapshot)"
  awk -v seconds="$seconds" '
    $1=="NEXT" {second=1;next}
    !second {for (i=2;i<=NF;i++) before[$1,i]=$i;next}
    !(($1,2) in before) {next}
    {d=$2-before[$1,2]; if(d<0) next}
    /^cpu/ {
      if(d>0) {
        busy=100*(1-($3-before[$1,3])/d)
        soft=100*($4-before[$1,4])/d
        steal=100*($5-before[$1,5])/d
        if (busy>=peak) {peak=busy; core=$1}
        if (soft>maxsoft) maxsoft=soft
        if (steal>maxsteal) maxsteal=steal
      }
      next
    }
    /^ppp.*_bytes/ {ppp++;printf "%s %.2f Mbps\n", $1,d*8/seconds/1000000;next}
    /^xl2tpd/ {sockets++;loss+=d}
    {printf "%s +%.0f\n",$1,d}
    END {
      if(core!="") printf "最高单核运行占比（含 steal） %s %.1f%%，各核 softirq 峰值 %.1f%%，steal 峰值 %.1f%%\n",core,peak,maxsoft,maxsteal
      if(!ppp) print "未找到持续在线的 L2TP PPP 接口，没有有效吞吐样本。"
      if(!sockets) print "无法确认持续在线的 xl2tpd 套接字，丢包状态未知。"
      if(loss>0) print "xl2tpd 套接字丢包增加，结合 UdpRcvbufErrors 评估 tune-buffer。"
      print "PPP rx 是客户端上传，tx 是客户端下载。CPU、网络栈及分片计数为全机数据。"
    }
  ' <<<"$first
NEXT
$second"
}
