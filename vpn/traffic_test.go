package vpn

import (
	"reflect"
	"testing"
)

func TestParseVPNFirewallCounters(t *testing.T) {
	output := `Chain VPN-UI-FORWARD (1 references)
 pkts bytes target prot opt in out source destination
 10 1024 ACCEPT all -- ppp+ eth0 10.10.0.0/24 0.0.0.0/0
 20 2048 ACCEPT all -- eth0 ppp+ 0.0.0.0/0 10.10.0.0/24 ctstate RELATED,ESTABLISHED
 30 3072 ACCEPT all -- eth0 * 0.0.0.0/0 10.20.0.0/24 ctstate RELATED,ESTABLISHED
 40 4096 ACCEPT all -- * eth0 10.20.0.0/24 0.0.0.0/0
 99 9999 ACCEPT all -- ppp+ ppp+ 10.10.0.0/24 10.10.0.0/24
`

	got, err := parseVPNFirewallCounters(output, "eth0")
	if err != nil {
		t.Fatalf("parseVPNFirewallCounters() error = %v", err)
	}
	want := vpnFirewallCounters{
		L2TPUpload:    1024,
		L2TPDownload:  2048,
		IKEv2Upload:   4096,
		IKEv2Download: 3072,
	}
	if got != want {
		t.Fatalf("parseVPNFirewallCounters() = %#v, want %#v", got, want)
	}
}

func TestParseVPNFirewallCountersRequiresManagedChain(t *testing.T) {
	if _, err := parseVPNFirewallCounters("Chain INPUT (1 references)\n", "eth0"); err == nil {
		t.Fatal("expected missing VPN-UI-FORWARD chain to fail")
	}
}

func TestTrafficCounterDeltaHandlesNormalSamplesAndCounterReset(t *testing.T) {
	tests := []struct {
		current  uint64
		previous uint64
		want     int64
	}{
		{current: 1500, previous: 1000, want: 500},
		{current: 500, previous: 1000, want: 500},
		{current: 0, previous: 0, want: 0},
		{current: 1, previous: 1, want: 0},
	}
	for _, test := range tests {
		if got := trafficCounterDelta(test.current, test.previous); got != test.want {
			t.Errorf("trafficCounterDelta(%d, %d) = %d, want %d", test.current, test.previous, got, test.want)
		}
	}
}
