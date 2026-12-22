package xray

import "testing"

func TestInboundTrafficRegexDoesNotMatchPerUserCounters(t *testing.T) {
	if matches := trafficRegex.FindStringSubmatch("user>>>vpnui-inbound-7-client-0@local>>>traffic>>>uplink"); len(matches) != 0 {
		t.Fatalf("user stats must not be parsed as inbound traffic: %#v", matches)
	}
	if matches := trafficRegex.FindStringSubmatch("inbound>>>inbound-443>>>traffic>>>uplink"); len(matches) != 4 {
		t.Fatalf("inbound traffic should still match: %#v", matches)
	}
}
