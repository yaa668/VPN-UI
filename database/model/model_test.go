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


func TestGenXrayInboundConfigAddsStableStatsIdentityWithoutMutatingStoredSettings(t *testing.T) {
	tests := []struct {
		name     string
		protocol Protocol
		settings string
		wantPath string
	}{
		{name: "VMess", protocol: VMess, settings: `{"clients":[{"id":"uuid","alterId":0}]}`, wantPath: "clients"},
		{name: "VLESS", protocol: VLESS, settings: `{"clients":[{"id":"uuid","flow":""}]}`, wantPath: "clients"},
		{name: "Trojan", protocol: Trojan, settings: `{"clients":[{"password":"secret","flow":""}]}`, wantPath: "clients"},
		{name: "Shadowsocks", protocol: Shadowsocks, settings: `{"method":"aes-256-gcm","password":"secret","network":"tcp,udp"}`, wantPath: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			inbound := &Inbound{Id: 7, Port: 443, Protocol: test.protocol, Settings: test.settings, Tag: "test"}
			config := inbound.GenXrayInboundConfig()
			if inbound.Settings != test.settings {
				t.Fatal("runtime stats identity must not mutate the stored inbound settings")
			}
			var settings map[string]interface{}
			if err := json.Unmarshal(config.Settings, &settings); err != nil {
				t.Fatal(err)
			}
			if test.wantPath == "" {
				if settings["email"] != "vpnui-inbound-7-client-0@local" {
					t.Fatalf("generated shadowsocks email = %#v", settings["email"])
				}
				return
			}
			clients := settings[test.wantPath].([]interface{})
			user := clients[0].(map[string]interface{})
			if user["email"] != "vpnui-inbound-7-client-0@local" {
				t.Fatalf("generated %s email = %#v", test.name, user["email"])
			}
		})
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
