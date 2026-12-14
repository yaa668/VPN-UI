package vpn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildXL2TPDConfigUsesCustomPortAndL2TPDServiceName(t *testing.T) {
	got, err := buildXL2TPDConfig(1702)
	if err != nil {
		t.Fatalf("buildXL2TPDConfig() error = %v", err)
	}
	for _, want := range []string{
		"port = 1702",
		"ip range = 10.10.0.10-10.10.0.200",
		"local ip = 10.10.0.1",
		"name = l2tpd",
		"pppoptfile = /etc/ppp/options.xl2tpd",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("xl2tpd config missing %q", want)
		}
	}
}

func TestBuildXL2TPDConfigAlwaysUsesDefaultLNSWithoutPeerACL(t *testing.T) {
	got, err := buildXL2TPDConfig(1701)
	if err != nil {
		t.Fatalf("buildXL2TPDConfig() error = %v", err)
	}
	if !strings.Contains(got, "[global]\nport = 1701\naccess control = no\n") {
		t.Fatalf("global xl2tpd context must explicitly disable LAC peer ACL: %s", got)
	}
	if !strings.Contains(got, "\n[lns default]\n") {
		t.Fatalf("server LNS section must be named exactly 'default': %s", got)
	}
	if strings.Contains(got, "[lns vpn-ui]") || strings.Contains(got, "[lns l2tpd]") {
		t.Fatalf("server LNS must not be given a custom name: %s", got)
	}
	for _, required := range []string{
		"require chap = yes",
		"refuse pap = yes",
		"require authentication = yes",
		"pppoptfile = /etc/ppp/options.xl2tpd",
	} {
		if !strings.Contains(got, required) {
			t.Errorf("default LNS config missing %q", required)
		}
	}
}

func TestBuildPPPOptionsUsesHwdsl2PatternWithoutLock(t *testing.T) {
	got := buildPPPOptions()
	for _, want := range []string{
		"+mschap-v2",
		"ipcp-accept-local",
		"ipcp-accept-remote",
		"mtu 1280",
		"mru 1280",
		"proxyarp",
		"lcp-echo-failure 4",
		"lcp-echo-interval 30",
		"ms-dns 1.1.1.1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("PPP options missing %q", want)
		}
	}
	if !strings.Contains(got, "\nauth\n") {
		t.Fatal("production PPP options must require peer authentication")
	}
	if strings.Contains(got, "\nnoauth\n") {
		t.Fatal("production PPP options must not disable peer authentication")
	}
	if strings.Contains(got, "\nlock\n") {
		t.Fatal("PPP options must not contain the unsupported lock option")
	}
}

func TestBuildCHAPSecretsUsesConsistentL2TPServiceName(t *testing.T) {
	got := buildCHAPSecrets(map[string]string{
		"zeta":  "password-z",
		"alpha": "password-a",
	})
	if !strings.Contains(got, "\"alpha\" l2tpd \"password-a\" *") {
		t.Fatalf("missing alpha CHAP entry: %s", got)
	}
	if !strings.Contains(got, "\"zeta\" l2tpd \"password-z\" *") {
		t.Fatalf("missing zeta CHAP entry: %s", got)
	}
	if strings.Index(got, "alpha") > strings.Index(got, "zeta") {
		t.Fatal("CHAP secrets should be sorted for deterministic configuration")
	}
}

func TestBuildLibreswanConfigForL2TPIPsec(t *testing.T) {
	settings := Settings{
		L2TPEnabled:      true,
		L2TPIPsecEnabled: true,
		L2TPPort:         1701,
		L2TPPSK:          "example-l2tp-psk-123456",
	}
	conf, secrets, err := buildLibreswanConfig(settings, nil)
	if err != nil {
		t.Fatalf("buildLibreswanConfig() error = %v", err)
	}
	for _, want := range []string{
		"conn vpn-ui-l2tp-shared",
		"conn vpn-ui-l2tp",
		"leftprotoport=17/1701",
		"rightprotoport=17/%any",
		"authby=secret",
		"also=vpn-ui-l2tp-shared",
		"ike=aes128-sha2;modp3072",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("Libreswan L2TP config missing %q", want)
		}
	}
	if !strings.Contains(secrets, "%any %any : PSK \"example-l2tp-psk-123456\"") {
		t.Fatalf("missing L2TP PSK secret: %s", secrets)
	}
}

func TestValidateL2TPIPsecPSKRequiresFIPSCompatibleLength(t *testing.T) {
	if err := validateL2TPIPsecPSK("12345678"); err == nil {
		t.Fatal("8-byte L2TP IPsec PSK must be rejected")
	}
	if err := validateL2TPIPsecPSK("1234567890abcdef"); err != nil {
		t.Fatalf("16-byte L2TP IPsec PSK should be accepted: %v", err)
	}
	if err := validateL2TPIPsecPSK("1234567890abc def"); err == nil {
		t.Fatal("L2TP IPsec PSK containing spaces must be rejected")
	}
	if err := validateL2TPIPsecPSK(strings.Repeat("a", 129)); err == nil {
		t.Fatal("L2TP IPsec PSK longer than 128 characters must be rejected")
	}
}

func TestBuildLibreswanConfigRejectsShortL2TPPSK(t *testing.T) {
	settings := Settings{
		L2TPEnabled:      true,
		L2TPIPsecEnabled: true,
		L2TPPort:         1701,
		L2TPPSK:          "12345678",
	}
	if _, _, err := buildLibreswanConfig(settings, nil); err == nil {
		t.Fatal("buildLibreswanConfig must reject an 8-byte L2TP IPsec PSK")
	}
}

func TestBuildLibreswanConfigForAndroidIKEv2PSKWithoutClientIdentifier(t *testing.T) {
	settings := Settings{
		IKEv2Enabled: true,
		ServerID:     "vpn.example.com",
		IKEv2PSK:     "example-ikev2-psk-123456",
	}
	conf, secrets, err := buildLibreswanConfig(settings, nil)
	if err != nil {
		t.Fatalf("buildLibreswanConfig() error = %v", err)
	}
	for _, want := range []string{
		"conn vpn-ui-ikev2-psk",
		"leftid=@vpn.example.com",
		"rightid=%any",
		"rightaddresspool=10.20.0.10-10.20.0.200",
		"ikev2=insist",
		"authby=secret",
		"modecfgdns=1.1.1.1,8.8.8.8",
		"ike=aes_gcm-sha2_256;modp2048,aes256-sha2;modp2048,aes128-sha2;modp2048",
		"phase2alg=aes_gcm-null,aes256-sha2,aes128-sha2",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("Libreswan IKEv2 config missing %q", want)
		}
	}
	if !strings.Contains(secrets, "@vpn.example.com %any : PSK \"example-ikev2-psk-123456\"") {
		t.Fatalf("missing wildcard Android-compatible IKEv2 PSK secret: %s", secrets)
	}
	if strings.Contains(conf, "mobile-user") || strings.Contains(secrets, "mobile-user") {
		t.Fatal("native Android PSK mode must not require a VPN username")
	}
}

func TestBuildLibreswanConfigForIKEv2PSKWithOptionalIdentifierAndCustomPort(t *testing.T) {
	settings := Settings{
		IKEv2Enabled:    true,
		ServerID:        "vpn.example.com",
		IKEv2Identifier: "android-client",
		IKEv2PSK:        "example-ikev2-psk-123456",
		IKEv2CustomPort:  15555,
	}
	conf, secrets, err := buildLibreswanConfig(settings, nil)
	if err != nil {
		t.Fatalf("buildLibreswanConfig() error = %v", err)
	}
	for _, want := range []string{
		"conn vpn-ui-ikev2-psk",
		"rightid=@android-client",
		"conn vpn-ui-ikev2-psk-custom",
		"leftikeport=15555",
		"also=vpn-ui-ikev2-psk",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("Libreswan custom IKEv2 config missing %q", want)
		}
	}
	if !strings.Contains(secrets, "@vpn.example.com @android-client : PSK \"example-ikev2-psk-123456\"") {
		t.Fatalf("missing identifier-specific IKEv2 PSK secret: %s", secrets)
	}
}

func TestValidateIKEv2InboundPortKeepsStandardPortsAndRejectsNATTAsCustom(t *testing.T) {
	for _, port := range []int{500, 15000, 65535} {
		if err := ValidateIKEv2InboundPort(port); err != nil {
			t.Errorf("ValidateIKEv2InboundPort(%d) unexpectedly failed: %v", port, err)
		}
	}
	for _, port := range []int{0, 4500, 65536} {
		if err := ValidateIKEv2InboundPort(port); err == nil {
			t.Errorf("ValidateIKEv2InboundPort(%d) unexpectedly succeeded", port)
		}
	}
}

func TestLibreswanRereadSecretsUsesDebianCompatibleAutoCommand(t *testing.T) {
	got := libreswanRereadSecretsArgs()
	want := []string{"auto", "--rereadsecrets"}
	if len(got) != len(want) {
		t.Fatalf("Libreswan reread args = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Libreswan reread args = %#v, want %#v", got, want)
		}
	}
}

func TestLibreswanAutoRereadSecretsCommandIsRecognizedWhenInstalled(t *testing.T) {
	ipsec, err := exec.LookPath("ipsec")
	if err != nil {
		t.Skip("Libreswan is not installed in this environment")
	}
	args := append([]string{ipsec}, libreswanRereadSecretsArgs()...)
	out, runErr := exec.Command(args[0], args[1:]...).CombinedOutput()
	output := strings.ToLower(strings.TrimSpace(string(out)))
	for _, unsupported := range []string{"unknown ipsec command", "unknown option", "command not found", "not found"} {
		if strings.Contains(output, unsupported) {
			t.Fatalf("Libreswan rejected its supported auto secret-reload command: %s", output)
		}
	}
	if runErr != nil &&
		!strings.Contains(output, "pluto") &&
		!strings.Contains(output, "whack") &&
		!strings.Contains(output, "socket") &&
		!strings.Contains(output, "daemon") &&
		!strings.Contains(output, "no such file") &&
		!strings.Contains(output, "not running") {
		t.Fatalf("unexpected Libreswan secret-reload command error: %s: %v", output, runErr)
	}
}

func TestLibreswanID(t *testing.T) {
	if got := libreswanID("203.0.113.10"); got != "203.0.113.10" {
		t.Fatalf("IP identity = %q", got)
	}
	if got := libreswanID("vpn.example.com"); got != "@vpn.example.com" {
		t.Fatalf("FQDN identity = %q", got)
	}
	if got := libreswanID("mobile-user@vpn.example.com"); got != "mobile-user@vpn.example.com" {
		t.Fatalf("user-at-FQDN identity = %q", got)
	}
}

func TestGeneratedLibreswanConfigPassesParserWhenInstalled(t *testing.T) {
	ipsec, err := exec.LookPath("ipsec")
	if err != nil {
		t.Skip("Libreswan is not installed in this environment")
	}
	settings := Settings{
		L2TPEnabled:      true,
		L2TPIPsecEnabled: true,
		L2TPPort:         1701,
		L2TPPSK:          "example-l2tp-psk-123456",
		IKEv2Enabled:    true,
		ServerID:        "vpn.example.com",
		IKEv2PSK:        "example-ikev2-psk-123456",
		IKEv2CustomPort: 15555,
	}
	conf, _, err := buildLibreswanConfig(settings, nil)
	if err != nil {
		t.Fatalf("buildLibreswanConfig() error = %v", err)
	}
	path := filepath.Join(t.TempDir(), "ipsec.conf")
	data := "config setup\n    uniqueids=no\n\n" + conf
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{ipsec, "addconn", "--checkconfig", "--config", path}
	if os.Geteuid() != 0 {
		sudo, sudoErr := exec.LookPath("sudo")
		if sudoErr != nil {
			t.Skip("root or sudo is required for Libreswan parser validation")
		}
		args = append([]string{sudo}, args...)
	}
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil {
		t.Fatalf("Libreswan rejected generated config: %s: %v", strings.TrimSpace(string(out)), err)
	}
}

func TestGeneratedPPPOptionsPassPPPDParserWhenInstalled(t *testing.T) {
	pppd, err := exec.LookPath("pppd")
	if err != nil {
		t.Skip("pppd is not installed in this environment")
	}
	path := filepath.Join(t.TempDir(), "options.xl2tpd")
	if err := os.WriteFile(path, []byte(buildPPPOptions()), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{pppd, "dryrun", "notty", "file", path, "noauth"}
	if os.Geteuid() != 0 {
		sudo, sudoErr := exec.LookPath("sudo")
		if sudoErr != nil {
			t.Skip("root or sudo is required for pppd parser validation")
		}
		args = append([]string{sudo}, args...)
	}
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil {
		// In unprivileged containers the PPP kernel device may be unavailable.
		// pppd reaches this error only after parsing the options file, so this
		// still verifies option syntax without requiring /dev/ppp in CI.
		if strings.Contains(string(out), "Couldn't open the /dev/ppp device") {
			return
		}
		t.Fatalf("pppd rejected generated options: %s: %v", strings.TrimSpace(string(out)), err)
	}
}

func TestHasPPPControlCharacters(t *testing.T) {
	if hasPPPControlCharacters("username with spaces & punctuation!") {
		t.Fatal("printable credentials should be accepted")
	}
	if !hasPPPControlCharacters("bad\nusername") {
		t.Fatal("newline must be rejected to prevent PPP config injection")
	}
}


func TestValidateRequiredCredentialAllowsArbitraryNonEmptyPrintableValues(t *testing.T) {
	values := []string{
		strings.Repeat("x", 512),
		` user name !@#$%^&*()[]{};:'",./? `,
		"   ",
		"用户名-密码-测试",
	}
	for _, value := range values {
		if err := validateRequiredCredential("用户名", value); err != nil {
			t.Errorf("validateRequiredCredential(%q) unexpectedly failed: %v", value, err)
		}
	}
}

func TestValidateRequiredCredentialRejectsEmptyAndControlCharacters(t *testing.T) {
	values := []string{"", "bad\nusername", "bad\rusername", "bad\x00username", "bad\x01username", "bad\x7fusername"}
	for _, value := range values {
		if err := validateRequiredCredential("用户名", value); err == nil {
			t.Errorf("validateRequiredCredential(%q) unexpectedly succeeded", value)
		}
	}
}

func TestBuildCHAPSecretsQuotesWhitespaceAndPunctuation(t *testing.T) {
	got := buildCHAPSecrets(map[string]string{
		" user @vpn ": " pass with spaces! ",
	})
	want := `" user @vpn " l2tpd " pass with spaces! " *`
	if !strings.Contains(got, want) {
		t.Fatalf("CHAP secrets missing quoted printable credentials: %s", got)
	}
}


func TestValidateIKEv2IdentifierIsOptionalAndValidatedWhenSet(t *testing.T) {
	accepted := []string{"", "android-client", "client_1", "client@example.com", "203.0.113.10"}
	for _, value := range accepted {
		if err := validateIKEv2Identifier(value); err != nil {
			t.Errorf("validateIKEv2Identifier(%q) unexpectedly failed: %v", value, err)
		}
	}

	rejected := []string{"client id", "bad\\nidentifier", "标识符", strings.Repeat("a", 129)}
	for _, value := range rejected {
		if err := validateIKEv2Identifier(value); err == nil {
			t.Errorf("validateIKEv2Identifier(%q) unexpectedly succeeded", value)
		}
	}
}

func TestValidateIKEv2PSKRequiresValueWithoutLengthLimit(t *testing.T) {
	accepted := []string{
		"a",
		"1",
		"!@#",
		strings.Repeat("p", 512),
	}
	for _, value := range accepted {
		if err := validateIKEv2PSK(value); err != nil {
			t.Errorf("validateIKEv2PSK(%q) unexpectedly failed: %v", value, err)
		}
	}

	rejected := []string{"", " ", "psk with spaces", "bad\\npsk", "密码"}
	for _, value := range rejected {
		if err := validateIKEv2PSK(value); err == nil {
			t.Errorf("validateIKEv2PSK(%q) unexpectedly succeeded", value)
		}
	}
}
