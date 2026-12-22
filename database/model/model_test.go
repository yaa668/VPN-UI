package model

import (
	"encoding/json"
	"testing"
)

func TestInboundIsVPNProtocol(t *testing.T) {
	tests := []struct {
		name     string
		protocol Protocol
		want     bool
	}{
		{name: "L2TP", protocol: L2TP, want: true},
		{name: "IKEv2", protocol: IKEv2, want: true},
		{name: "VMess", protocol: VMess, want: false},
		{name: "VLESS", protocol: VLESS, want: false},
		{name: "Trojan", protocol: Trojan, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			inbound := &Inbound{Protocol: test.protocol}
			if got := inbound.IsVPNProtocol(); got != test.want {
				t.Fatalf("IsVPNProtocol() = %v, want %v", got, test.want)
			}
		})
	}
}


func TestNoImplicitUserStatsIdentity(t *testing.T) {
	for _, proto := range []Protocol{VMess, VLESS, Trojan, Shadowsocks, Http, Dokodemo, "socks", "mtproto"} {
		for _, raw := range []string{`{"clients":[{"id":"uuid"}]}`, `{"network":"tcp,udp"}`} {
			inbound := &Inbound{Protocol: proto, Settings: raw}
			if string(inbound.GenXrayInboundConfig().Settings) != raw {
				t.Fatalf("%s changed user settings", proto)
			}
		}
	}
}

func TestGenXrayInboundConfigPreservesExistingClientEmail(t *testing.T) {
	inbound := &Inbound{
		Id: 9, Port: 8443, Protocol: VMess,
		Settings: `{"clients":[{"id":"uuid","email":"customer@example.com"}]}`,
	}
	config := inbound.GenXrayInboundConfig()
	var settings map[string]interface{}
	if err := json.Unmarshal(config.Settings, &settings); err != nil {
		t.Fatal(err)
	}
	email := settings["clients"].([]interface{})[0].(map[string]interface{})["email"]
	if email != "customer@example.com" {
		t.Fatalf("existing email changed: %#v", email)
	}
}
