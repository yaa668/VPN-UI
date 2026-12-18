package vpn

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseL2TPPerformanceConfig(t *testing.T) {
	got, err := parseL2TPPerformanceConfig(strings.NewReader("# test\nL2TP_MTU=1360\nL2TP_MRU=1320\nL2TP_MSS_CLAMP=false\n"))
	if err != nil {
		t.Fatalf("parseL2TPPerformanceConfig() error = %v", err)
	}
	if got.MTU != 1360 || got.MRU != 1320 || got.MSSClamp {
		t.Fatalf("unexpected config: %+v", got)
	}
}

func TestParseL2TPPerformanceConfigDefaults(t *testing.T) {
	got, err := parseL2TPPerformanceConfig(strings.NewReader("# empty config\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := defaultL2TPPerformanceConfig()
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseL2TPPerformanceConfigRejectsInvalidValues(t *testing.T) {
	cases := []string{
		"L2TP_MTU=1199\n",
		"L2TP_MRU=1401\n",
		"L2TP_MTU=not-a-number\n",
		"L2TP_MSS_CLAMP=maybe\n",
		"UNKNOWN_SETTING=1\n",
		"L2TP_MTU=1360\nL2TP_MTU=1280\n",
		"L2TP_MTU 1360\n",
	}
	for _, input := range cases {
		if _, err := parseL2TPPerformanceConfig(strings.NewReader(input)); err == nil {
			t.Errorf("expected invalid config to fail: %q", input)
		}
	}
}

func TestLoadL2TPPerformanceConfigMissingFileUsesDefaults(t *testing.T) {
	got, err := loadL2TPPerformanceConfigFrom(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatal(err)
	}
	if got != defaultL2TPPerformanceConfig() {
		t.Fatalf("unexpected missing-file defaults: %+v", got)
	}
}

func TestBuildPPPOptionsWithMTU(t *testing.T) {
	got, err := buildPPPOptionsWithMTU(1360, 1320)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mtu 1360", "mru 1320", "novj", "+mschap-v2", "auth", "proxyarp", "ms-dns 1.1.1.1"} {
		if !strings.Contains(got, want) {
			t.Errorf("PPP options missing %q", want)
		}
	}
	if _, err := buildPPPOptionsWithMTU(1401, 1401); err == nil {
		t.Fatal("MTU/MRU above the supported range must be rejected")
	}
}

func TestLoadL2TPPerformanceConfigReadsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "performance.env")
	if err := os.WriteFile(path, []byte("L2TP_MTU=1280\nL2TP_MRU=1280\nL2TP_MSS_CLAMP=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := loadL2TPPerformanceConfigFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.MTU != 1280 || got.MRU != 1280 || !got.MSSClamp {
		t.Fatalf("unexpected loaded config: %+v", got)
	}
}

func TestTransportProfileIsolation(t *testing.T) {
	c, err := parseL2TPPerformanceConfig(strings.NewReader("L2TP_MTU=1360\nL2TP_MRU=1320\nL2TP_IPSEC_MTU=1280\n"))
	if err != nil { t.Fatal(err) }
	if a,b := c.effective(false); a != 1360 || b != 1320 { t.Fatal("changed plain L2TP") }
	if a,b := c.effective(true); a != 1280 || b != 1280 { t.Fatal("wrong IPsec MTU") }
	c.PlainMTU = 1400
	if a,b := c.effective(false); a != 1400 || b != 1400 { t.Fatal("wrong plain MTU") }
	for _, input := range []string{"L2TP_PLAIN_MTU=0","L2TP_IPSEC_MTU=1401","L2TP_PLAIN_MTU=1300\nL2TP_PLAIN_MTU=1301"} {
		if _, err := parseL2TPPerformanceConfig(strings.NewReader(input)); err == nil { t.Fatal(input) }
	}
}

func TestUpdatePPPSize(t *testing.T) {
	old := "+mschap-v2\nauth\nmtu 1360\nmru 1320\nms-dns 192.0.2.10\n"
	want := "+mschap-v2\nauth\nmtu 1280\nmru 1280\nms-dns 192.0.2.10\n"
	got, err := updatePPPSize(old, 1280, 1280)
	if err != nil || got != want { t.Fatalf("PPP options %q %v", got, err) }
	for _, unsafe := range []string{"",old+"mtu 1400\n","mtu 1300\nmru 1300\n"} {
		if _, err := updatePPPSize(unsafe,1280,1280); err == nil { t.Fatal("should reject unmanaged or ambiguous options") }
	}
}
