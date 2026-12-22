package vpn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirewallAddsMSSClampOnlyForL2TPPPP(t *testing.T) {
	testFirewallScript(t, true, false, func(log string) {
		for _, want := range []string{
			"-t mangle -A VPN-UI-L2TP-MSS -i ppp+ -o eth0 -s 10.10.0.0/24",
			"-t mangle -A VPN-UI-L2TP-MSS -i eth0 -o ppp+ -d 10.10.0.0/24",
			"-j TCPMSS --clamp-mss-to-pmtu",
			"-w 2 -t mangle -I FORWARD 1 -p tcp --tcp-flags SYN,RST SYN -j VPN-UI-L2TP-MSS",
		} {
			if !strings.Contains(log, want) {
				t.Errorf("firewall command log missing %q", want)
			}
		}
	})
}

func TestFirewallDoesNotAddL2TPMSSRulesWhenL2TPDisabled(t *testing.T) {
	testFirewallScript(t, false, true, func(log string) {
		if strings.Contains(log, "-t mangle -A VPN-UI-L2TP-MSS") {
			t.Fatal("L2TP MSS rules must not be installed when L2TP is disabled")
		}
		if !strings.Contains(log, "-s 10.20.0.0/24") {
			t.Fatal("IKEv2 forwarding rules should remain present")
		}
	})
}

func testFirewallScript(t *testing.T, l2tpEnabled, ikev2Enabled bool, verify func(string)) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is required for firewall integration tests")
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(tmp, "iptables.log")
	writeStub := func(name, body string) {
		t.Helper()
		path := filepath.Join(bin, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	writeStub("ip", "if [ \"$1\" = \"-4\" ] && [ \"$2\" = \"route\" ]; then echo \"default via 192.0.2.1 dev eth0\"; fi")
	writeStub("sysctl", "if [ \"$1\" = \"-n\" ]; then echo 1; exit 0; fi; exit 0")
	writeStub("iptables", "printf '%s\\n' \"$*\" >> \"$IPTABLES_LOG\"; for arg in \"$@\"; do if [ \"$arg\" = \"-C\" ]; then exit 1; fi; done; exit 0")

	firewallConfig := filepath.Join(tmp, "firewall.env")
	l2tpValue := "false"
	if l2tpEnabled {
		l2tpValue = "true"
	}
	ikev2Value := "false"
	if ikev2Enabled {
		ikev2Value = "true"
	}
	ipsecValue := "false"
	if l2tpEnabled || ikev2Enabled {
		ipsecValue = "true"
	}
	config := "IPSEC_ENABLED=" + ipsecValue + "\nIKEV2_ENABLED=" + ikev2Value + "\nIKEV2_CUSTOM_PORT=500\nL2TP_ENABLED=" + l2tpValue + "\nL2TP_IPSEC_ENABLED=" + l2tpValue + "\nL2TP_PORT=1701\n"
	if err := os.WriteFile(firewallConfig, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	performanceConfig := filepath.Join(tmp, "performance.env")
	if err := os.WriteFile(performanceConfig, []byte("L2TP_MTU=1360\nL2TP_MRU=1360\nL2TP_MSS_CLAMP=true\n"), 0600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "firewall.sh")
	cmd.Env = []string{
		"PATH=" + bin + ":" + os.Getenv("PATH"),
		"IPTABLES_LOG=" + logPath,
		"VPN_UI_FIREWALL_CONFIG=" + firewallConfig,
		"VPN_UI_L2TP_PERFORMANCE_CONFIG=" + performanceConfig,
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("firewall script failed: %s: %v", output, err)
	}
	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	verify(string(logBytes))
}
