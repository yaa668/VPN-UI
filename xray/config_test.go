package xray

import (
	"encoding/json"
	"testing"

	"x-ui/util/json_util"
)

func TestEnableUserTrafficStatsPreservesExistingPolicy(t *testing.T) {
	config := &Config{Policy: json_util.RawMessage(`{
		"system":{"statsInboundUplink":true,"statsInboundDownlink":true},
		"levels":{"0":{"handshake":4,"connIdle":300}}
	}`)}
	if err := config.EnableUserTrafficStats(); err != nil {
		t.Fatal(err)
	}

	var policy map[string]interface{}
	if err := json.Unmarshal(config.Policy, &policy); err != nil {
		t.Fatal(err)
	}
	system := policy["system"].(map[string]interface{})
	if system["statsInboundUplink"] != true || system["statsInboundDownlink"] != true {
		t.Fatalf("existing system policy was not preserved: %#v", system)
	}
	levelZero := policy["levels"].(map[string]interface{})["0"].(map[string]interface{})
	if levelZero["handshake"] != float64(4) || levelZero["connIdle"] != float64(300) {
		t.Fatalf("existing level 0 policy was not preserved: %#v", levelZero)
	}
	if levelZero["statsUserUplink"] != true || levelZero["statsUserDownlink"] != true {
		t.Fatalf("user traffic stats not enabled: %#v", levelZero)
	}
}


func TestInboundTrafficRegexDoesNotMatchPerUserCounters(t *testing.T) {
	if matches := trafficRegex.FindStringSubmatch("user>>>vpnui-inbound-7-client-0@local>>>traffic>>>uplink"); len(matches) != 0 {
		t.Fatalf("user stats must not be parsed as inbound traffic: %#v", matches)
	}
	if matches := trafficRegex.FindStringSubmatch("inbound>>>inbound-443>>>traffic>>>uplink"); len(matches) != 4 {
		t.Fatalf("inbound traffic should still match: %#v", matches)
	}
}
