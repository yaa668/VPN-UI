package model

import "testing"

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
