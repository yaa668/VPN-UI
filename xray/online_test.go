package xray

import (
	"testing"
	"time"
)

func TestParseEstablishedTCPClientIPs(t *testing.T) {
	output := `ESTAB 0 0 10.0.0.1:443 203.0.113.10:51000
ESTAB 0 0 10.0.0.1:443 203.0.113.10:51001
ESTAB 0 0 127.0.0.1:443 203.0.113.12:54000
ESTAB 0 0 10.0.0.1:8443 203.0.113.11:52000
ESTAB 0 0 127.0.0.1:443 127.0.0.1:53000
`
	got := parseEstablishedTCPClientIPs(output, map[int]struct{}{443: {}})
	if len(got[443]) != 2 {
		t.Fatalf("expected two distinct remote IPs on port 443, got %#v", got)
	}
	if _, ok := got[443]["203.0.113.10"]; !ok {
		t.Fatalf("expected remote IP to be retained: %#v", got)
	}
	if _, ok := got[443]["203.0.113.12"]; !ok {
		t.Fatalf("expected loopback-bound inbound to retain external client IP: %#v", got)
	}
}

func TestParseUDPConntrackClientIPsSupportsProcAndCLIFormats(t *testing.T) {
	output := `ipv4 2 udp 17 29 src=203.0.113.20 dst=198.51.100.2 sport=53000 dport=443 [UNREPLIED] src=198.51.100.2 dst=203.0.113.20 sport=443 dport=53000
udp 17 29 src=203.0.113.21 dst=198.51.100.2 sport=53001 dport=443 [UNREPLIED] src=198.51.100.2 dst=203.0.113.21 sport=443 dport=53001
ipv4 2 udp 17 29 src=203.0.113.22 dst=198.51.100.2 sport=53002 dport=8443 [UNREPLIED] src=198.51.100.2 dst=203.0.113.22 sport=8443 dport=53002
`
	got := parseUDPConntrackClientIPs(output, map[int]struct{}{443: {}})
	if len(got[443]) != 2 {
		t.Fatalf("expected two UDP client IPs on port 443, got %#v", got)
	}
}

func TestOnlineUserTrackerUsesTrafficDeltaAndExpires(t *testing.T) {
	tracker := &OnlineUserTracker{}
	now := time.Now()
	if got := tracker.Update([]*UserTraffic{{Email: "one@local", Up: 10}}, now, time.Minute); got != 1 {
		t.Fatalf("first active count = %d, want 1", got)
	}
	if got := tracker.Update([]*UserTraffic{{Email: "one@local", Up: 10}}, now.Add(10*time.Second), time.Minute); got != 1 {
		t.Fatalf("unchanged counters should remain active during window, got %d", got)
	}
	// The existing traffic collector resets counters; a lower positive value
	// is new traffic after that reset and must refresh activity.
	if got := tracker.Update([]*UserTraffic{{Email: "one@local", Up: 2}}, now.Add(20*time.Second), time.Minute); got != 1 {
		t.Fatalf("counter reset with new traffic should remain active, got %d", got)
	}
	if got := tracker.Update(nil, now.Add(81*time.Second), time.Minute); got != 0 {
		t.Fatalf("expired user count = %d, want 0", got)
	}
}

func TestCountDistinctClientIPsAndProtocolFallback(t *testing.T) {
	byPort := map[int]map[string]struct{}{
		443:  {"203.0.113.1": {}, "203.0.113.2": {}},
		8443: {"203.0.113.1": {}, "203.0.113.3": {}},
	}
	if got := CountDistinctClientIPs(byPort); got != 3 {
		t.Fatalf("distinct device IP count = %d, want 3", got)
	}
	endpoints := []InboundEndpoint{
		{Port: 443, Protocol: "vmess"},
		{Port: 8443, Protocol: "socks"},
	}
	if got := CountDistinctClientIPsForProtocols(endpoints, byPort, map[string]bool{"socks": true}); got != 2 {
		t.Fatalf("IP-identified user count = %d, want 2", got)
	}
}
