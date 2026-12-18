package vpn

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"x-ui/database/model"
)

const (
	l2tpServiceName = "l2tpd"
	l2tpLocalIP     = "10.10.0.1"
	l2tpIPRange     = "10.10.0.10-10.10.0.200"
	l2tpSubnet      = "10.10.0.0/24"
	ikev2IPRange    = "10.20.0.10-10.20.0.200"
	ikev2Subnet     = "10.20.0.0/24"
)

func buildXL2TPDConfig(port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("L2TP 入站端口无效: %d", port)
	}
	return fmt.Sprintf(
		"[global]\nport = %d\naccess control = no\n\n[lns default]\nip range = %s\nlocal ip = %s\nrequire chap = yes\nrefuse pap = yes\nrequire authentication = yes\nname = %s\npppoptfile = /etc/ppp/options.xl2tpd\nlength bit = yes\n",
		port, l2tpIPRange, l2tpLocalIP, l2tpServiceName,
	), nil
}

// These PPP options follow the hwdsl2/setup-ipsec-vpn L2TP pattern.
// The old unconditional "lock" option is intentionally not emitted.
func buildPPPOptions() string {
	options, _ := buildPPPOptionsWithMTU(1280, 1280)
	return options
}

func buildCHAPSecrets(users map[string]string) string {
	names := make([]string, 0, len(users))
	for username := range users {
		names = append(names, username)
	}
	sort.Strings(names)

	var b strings.Builder
	for _, username := range names {
		b.WriteString(fmt.Sprintf("%s %s %s *\n",
			quotePPPSecretField(username),
			l2tpServiceName,
			quotePPPSecretField(users[username]),
		))
	}
	return b.String()
}

// The L2TP/PPP configuration follows the hwdsl2 Libreswan + xl2tpd
// architecture. The IKEv2 section supports Android native PSK authentication,
// an optional client identity, and an additional non-standard IKE listener.
func buildLibreswanConfig(settings Settings, users []model.VPNUser) (string, string, error) {
	var conf strings.Builder
	conf.WriteString("# Managed by VPN-UI. Generated for Libreswan; do not edit manually.\n")

	var secrets strings.Builder
	secrets.WriteString("# Managed by VPN-UI. Generated for Libreswan; do not edit manually.\n")

	if settings.L2TPEnabled && settings.L2TPIPsecEnabled {
		if settings.L2TPPort < 1 || settings.L2TPPort > 65535 {
			return "", "", fmt.Errorf("L2TP 入站端口无效: %d", settings.L2TPPort)
		}
		if err := validateL2TPIPsecPSK(settings.L2TPPSK); err != nil {
			return "", "", err
		}

		conf.WriteString("\nconn vpn-ui-l2tp-shared\n")
		conf.WriteString("    left=%defaultroute\n")
		if strings.TrimSpace(settings.ServerHost) != "" {
			conf.WriteString("    leftid=" + libreswanID(settings.ServerHost) + "\n")
		}
		conf.WriteString("    right=%any\n")
		conf.WriteString("    encapsulation=yes\n")
		conf.WriteString("    authby=secret\n")
		conf.WriteString("    pfs=no\n")
		conf.WriteString("    rekey=no\n")
		conf.WriteString("    dpddelay=30\n")
		conf.WriteString("    dpdtimeout=300\n")
		conf.WriteString("    ikev2=never\n")
		// Some clients offer AES128/SHA2_256 with MODP3072. Keep the
		// hwdsl2-compatible MODP2048 fallbacks while explicitly accepting
		// the observed MODP3072 proposal instead of failing Main Mode.
		conf.WriteString("    ike=aes128-sha2;modp3072,aes256-sha2;modp3072,aes256-sha2;modp2048,aes128-sha2;modp2048,aes256-sha1;modp2048,aes128-sha1;modp2048\n")
		conf.WriteString("    phase2alg=aes_gcm-null,aes128-sha1,aes256-sha1,aes256-sha2_512,aes128-sha2,aes256-sha2\n")
		conf.WriteString("    ikelifetime=24h\n")
		conf.WriteString("    salifetime=24h\n")
		conf.WriteString("    sha2-truncbug=no\n")
		conf.WriteString("\nconn vpn-ui-l2tp\n")
		conf.WriteString("    auto=add\n")
		conf.WriteString(fmt.Sprintf("    leftprotoport=17/%d\n", settings.L2TPPort))
		conf.WriteString("    rightprotoport=17/%any\n")
		conf.WriteString("    type=transport\n")
		conf.WriteString("    also=vpn-ui-l2tp-shared\n")
		secrets.WriteString(fmt.Sprintf("%%any %%any : PSK %q\n", settings.L2TPPSK))
	}

	if settings.IKEv2Enabled {
		serverID := strings.TrimSpace(settings.ServerID)
		if serverID == "" {
			return "", "", errors.New("IKEv2 服务器标识不能为空")
		}

		ikev2Secrets := make(map[string]string)
		if settings.IKEv2PSK != "" {
			// Unified inbound mode uses one shared PSK. An empty client
			// identifier deliberately matches any Android native client ID.
			ikev2Secrets[strings.TrimSpace(settings.IKEv2Identifier)] = settings.IKEv2PSK
		} else {
			// Keep the legacy per-user IKEv2 profiles working until they are
			// migrated to the unified inbound editor.
			now := time.Now().Unix() * 1000
			for _, user := range users {
				if !user.Enabled || (user.ExpiryTime > 0 && user.ExpiryTime <= now) || !user.IKEv2Enabled {
					continue
				}
				psk, err := DecryptSecret(user.PSKCipher)
				if err != nil {
					return "", "", fmt.Errorf("解密用户 %s 的 IKEv2 PSK 失败: %w", user.Username, err)
				}
				if psk != "" {
					ikev2Secrets[user.Username+"@"+serverID] = psk
				}
			}
		}
		if len(ikev2Secrets) == 0 {
			return "", "", errors.New("IKEv2 已启用，但没有可用的 PSK")
		}

		rightID := "%any"
		if settings.IKEv2PSK != "" && strings.TrimSpace(settings.IKEv2Identifier) != "" {
			rightID = libreswanID(settings.IKEv2Identifier)
		}

		conf.WriteString("\nconn vpn-ui-ikev2-psk\n")
		conf.WriteString("    left=%defaultroute\n")
		conf.WriteString("    leftid=" + libreswanID(serverID) + "\n")
		conf.WriteString("    leftsubnet=0.0.0.0/0\n")
		conf.WriteString("    right=%any\n")
		conf.WriteString("    rightid=" + rightID + "\n")
		conf.WriteString("    rightaddresspool=" + ikev2IPRange + "\n")
		conf.WriteString("    modecfgdns=1.1.1.1,8.8.8.8\n")
		conf.WriteString("    narrowing=yes\n")
		conf.WriteString("    dpddelay=30\n")
		conf.WriteString("    dpdtimeout=120\n")
		conf.WriteString("    dpdaction=clear\n")
		conf.WriteString("    auto=add\n")
		conf.WriteString("    ikev2=insist\n")
		conf.WriteString("    authby=secret\n")
		conf.WriteString("    rekey=no\n")
		conf.WriteString("    pfs=yes\n")
		// Offer both modern AES-GCM and CBC/SHA2 suites for native Android
		// IKEv2/IPSec PSK clients with differing proposal capabilities.
		conf.WriteString("    ike=aes_gcm-sha2_256;modp2048,aes256-sha2;modp2048,aes128-sha2;modp2048\n")
		conf.WriteString("    phase2alg=aes_gcm-null,aes256-sha2,aes128-sha2\n")
		conf.WriteString("    fragmentation=yes\n")
		conf.WriteString("    encapsulation=yes\n")
		conf.WriteString("    mobike=yes\n")

		clientIDs := make([]string, 0, len(ikev2Secrets))
		for clientID := range ikev2Secrets {
			clientIDs = append(clientIDs, clientID)
		}
		sort.Strings(clientIDs)
		for _, clientID := range clientIDs {
			secretClientID := "%any"
			if clientID != "" {
				secretClientID = libreswanID(clientID)
			}
			secrets.WriteString(fmt.Sprintf("%s %s : PSK %q\n",
				libreswanID(serverID), secretClientID, ikev2Secrets[clientID]))
		}

		// UDP 500/4500 remain the native standard listeners. A non-500
		// inbound port adds a separate Libreswan IKE listener for clients
		// that explicitly support a custom remote UDP port.
		if settings.IKEv2CustomPort > 0 {
			if err := ValidateIKEv2InboundPort(settings.IKEv2CustomPort); err != nil {
				return "", "", err
			}
			if settings.IKEv2CustomPort != 500 {
				conf.WriteString("\nconn vpn-ui-ikev2-psk-custom\n")
				conf.WriteString(fmt.Sprintf("    leftikeport=%d\n", settings.IKEv2CustomPort))
				conf.WriteString("    also=vpn-ui-ikev2-psk\n")
			}
		}
	}
	return conf.String(), secrets.String(), nil
}

func libreswanID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "%") || strings.HasPrefix(value, "@") {
		return value
	}
	if net.ParseIP(value) != nil || strings.Contains(value, "@") {
		return value
	}
	return "@" + value
}

func libreswanInstalled() bool {
	out, err := exec.Command("ipsec", "--version").CombinedOutput()
	return err == nil && strings.Contains(strings.ToLower(string(out)), "libreswan")
}

func validateLibreswanConfig() error {
	out, err := exec.Command("ipsec", "addconn", "--checkconfig").CombinedOutput()
	if err != nil {
		return fmt.Errorf("Libreswan 配置校验失败: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func libreswanRereadSecretsArgs() []string {
	// Debian 12's Libreswan package exposes secret reload through "ipsec auto".
	// The direct "ipsec rereadsecrets" wrapper is not present in that release.
	return []string{"auto", "--rereadsecrets"}
}

func rereadLibreswanSecrets() error {
	args := libreswanRereadSecretsArgs()
	out, err := exec.Command("ipsec", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("重新加载 Libreswan PSK 失败（ipsec %s）: %s: %w",
			strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

func validatePPPOptions() error {
	if _, err := exec.LookPath("pppd"); err != nil {
		return errors.New("未检测到 pppd，请安装 Debian ppp 软件包")
	}
	// /dev/ppp alone does not indicate support for PPP over L2TP.
	if _, err := os.Stat("/dev/ppp"); os.IsNotExist(err) {
		if err := exec.Command("modprobe", "ppp_generic").Run(); err != nil {
			log.Printf("L2TP ppp_generic: %v", err)
		}
	}
	if _, err := os.Stat("/sys/module/l2tp_ppp"); os.IsNotExist(err) {
		if err := exec.Command("modprobe", "l2tp_ppp").Run(); err != nil {
			if fallback := exec.Command("modprobe", "pppol2tp").Run(); fallback != nil {
				log.Printf("L2TP kernel module unavailable or built-in (%v, %v), verify xl2tpd session mode", err, fallback)
			}
		}
	}
	if _, err := os.Stat("/dev/ppp"); err != nil {
		return errors.New("内核 PPP 设备 /dev/ppp 不存在，无法建立 L2TP 会话；请检查 ppp_generic 内核模块")
	}
	// This is a syntax-only validation. The production options file intentionally
	// keeps "auth" so xl2tpd requires the client to authenticate with CHAP.
	// pppd dryrun checks authentication secrets before any session exists, and
	// must not reject a valid options file just because it is being validated
	// before the generated chap-secrets file is available. "noauth" is an
	// invocation-only override; it is NOT written to options.xl2tpd.
	out, err := exec.Command("pppd", "dryrun", "notty", "file", "/etc/ppp/options.xl2tpd", "noauth").CombinedOutput()
	if err != nil {
		return fmt.Errorf("PPP 配置校验失败: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func detectWANInterface() string {
	out, err := exec.Command("ip", "-4", "route", "show", "default").CombinedOutput()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == "dev" {
				return fields[i+1]
			}
		}
	}
	return ""
}

func pppInterfaceNames() []string {
	out, err := exec.Command("ip", "-o", "-4", "addr", "show").CombinedOutput()
	if err != nil {
		return []string{}
	}
	seen := make(map[string]bool)
	var result []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSuffix(fields[1], ":")
		if strings.HasPrefix(name, "ppp") && !seen[name] {
			seen[name] = true
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result
}

func ipForwardEnabled() bool {
	out, err := exec.Command("sysctl", "-n", "net.ipv4.ip_forward").CombinedOutput()
	return err == nil && strings.TrimSpace(string(out)) == "1"
}

func iptablesRuleExists(table, chain string, args ...string) bool {
	commandArgs := []string{}
	if table != "" {
		commandArgs = append(commandArgs, "-t", table)
	}
	commandArgs = append(commandArgs, "-C", chain)
	commandArgs = append(commandArgs, args...)
	return exec.Command("iptables", commandArgs...).Run() == nil
}

func hasPPPControlCharacters(value string) bool {
	for _, r := range value {
		if r == 0 || r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func pppDeviceReady() bool {
	info, err := os.Stat("/dev/ppp")
	return err == nil && info.Mode()&os.ModeDevice != 0
}
