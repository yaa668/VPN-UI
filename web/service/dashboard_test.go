package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/shirou/gopsutil/net"
)

func TestWANOnlyAndReset(t *testing.T) {
	first:=&Status{T:time.Now()}
	stats:=[]net.IOCountersStat{{Name:"ppp0",BytesSent:8000},{Name:"eth0",BytesSent:500,BytesRecv:300}}
	updateWAN(first,nil,"eth0",stats)
	if first.NetTraffic.Sent != 500 || first.NetIO.Up!=0 { t.Fatal(first) }
	second:=&Status{T:first.T.Add(5*time.Second)}
	stats[1].BytesSent=1000
	stats[1].BytesRecv=1
	updateWAN(second,first,"eth0",stats)
	if second.NetIO.Up!=100 || second.NetIO.Down!=0 { t.Fatal(second) }
	fresh:=&Status{T:second.T.Add(5*time.Second)}
	updateWAN(fresh,second,"ppp0",stats)
	if fresh.NetIO.Up!=0 {t.Fatal("carried old interface counters")}
	data,_:=json.Marshal(fresh)
	if !strings.Contains(string(data),"tcpCount") || !strings.Contains(string(data),"udpCount") || strings.Contains(string(data),"online") {t.Fatal(string(data))}
}

func TestDefaultDirectRoutes(t *testing.T) {
	var config struct {
		Outbounds []struct { Protocol string }
		Routing struct { Rules []struct { OutboundTag string } }
	}
	if err:=json.Unmarshal([]byte(xrayTemplateConfig), &config); err!=nil {t.Fatal(err)}
	if len(config.Outbounds)==0 || config.Outbounds[0].Protocol!="freedom" {t.Fatal("default direct egress missing")}
	for _,rule:=range config.Routing.Rules {
		if rule.OutboundTag!="api" && rule.OutboundTag!="blocked" {t.Fatal("unexpected extra outbound")}
	}
}
