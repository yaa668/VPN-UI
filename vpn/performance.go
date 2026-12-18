package vpn

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const (
	l2tpPerformanceConfigPath = "/etc/x-ui/vpn-ui-l2tp-performance.env"
	defaultL2TPMTU             = 1360
	defaultL2TPMRU             = 1360
	minL2TPMTU                 = 1200
	maxL2TPMTU                 = 1400
)

// L2TPPerformanceConfig contains only L2TP-specific transport tuning.
// It is deliberately stored outside the panel database so no schema or
// IKEv2 settings are changed by the performance feature.
type L2TPPerformanceConfig struct {
	MTU      int
	MRU      int
	MSSClamp bool
	PlainMTU int
	IPsecMTU int
}

func defaultL2TPPerformanceConfig() L2TPPerformanceConfig {
	return L2TPPerformanceConfig{
		MTU:      defaultL2TPMTU,
		MRU:      defaultL2TPMRU,
		MSSClamp: true,
	}
}

func validateL2TPMTUMRU(mtu, mru int) error {
	if mtu < minL2TPMTU || mtu > maxL2TPMTU {
		return fmt.Errorf("L2TP MTU 必须在 %d-%d 之间", minL2TPMTU, maxL2TPMTU)
	}
	if mru < minL2TPMTU || mru > maxL2TPMTU {
		return fmt.Errorf("L2TP MRU 必须在 %d-%d 之间", minL2TPMTU, maxL2TPMTU)
	}
	return nil
}

func parseL2TPPerformanceConfig(reader io.Reader) (L2TPPerformanceConfig, error) {
	config := defaultL2TPPerformanceConfig()
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return config, fmt.Errorf("L2TP 性能配置格式无效: %q", line)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if seen[key] {
			return config, fmt.Errorf("L2TP 性能配置项重复: %s", key)
		}
		seen[key] = true
		switch key {
		case "L2TP_MTU", "L2TP_MRU", "L2TP_PLAIN_MTU", "L2TP_IPSEC_MTU":
			n, err := strconv.Atoi(value)
			if err != nil {
				return config, fmt.Errorf("%s 必须是整数", key)
			}
			if err := validateL2TPMTUMRU(n, n); err != nil {
				return config, err
			}
			switch key {
			case "L2TP_MTU":
				config.MTU = n
			case "L2TP_MRU":
				config.MRU = n
			case "L2TP_PLAIN_MTU":
				config.PlainMTU = n
			case "L2TP_IPSEC_MTU":
				config.IPsecMTU = n
			}
		case "L2TP_MSS_CLAMP":
			switch strings.ToLower(value) {
			case "true", "1", "yes", "on":
				config.MSSClamp = true
			case "false", "0", "no", "off":
				config.MSSClamp = false
			default:
				return config, errors.New("L2TP_MSS_CLAMP 只允许 true 或 false")
			}
		default:
			return config, fmt.Errorf("未知的 L2TP 性能配置项: %s", key)
		}
	}
	if err := scanner.Err(); err != nil {
		return config, err
	}
	if err := validateL2TPMTUMRU(config.MTU, config.MRU); err != nil {
		return config, err
	}
	return config, nil
}

func loadL2TPPerformanceConfig() (L2TPPerformanceConfig, error) {
	return loadL2TPPerformanceConfigFrom(l2tpPerformanceConfigPath)
}

func loadL2TPPerformanceConfigFrom(path string) (L2TPPerformanceConfig, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		// Keep upgrades from hand-managed/older installations safe while the
		// installer creates the explicit 1360-byte performance profile.
		return defaultL2TPPerformanceConfig(), nil
	}
	if err != nil {
		return L2TPPerformanceConfig{}, err
	}
	defer file.Close()
	return parseL2TPPerformanceConfig(file)
}

// Existing installations retain both (possibly asymmetric) values unless
// the operator has tested and selected a profile for this transport.
func (c L2TPPerformanceConfig) effective(ipsec bool) (int, int) {
	mtu := c.PlainMTU
	if ipsec {
		mtu = c.IPsecMTU
	}
	if mtu != 0 {
		return mtu, mtu
	}
	return c.MTU, c.MRU
}

func buildPPPOptionsWithMTU(mtu, mru int) (string, error) {
	if err := validateL2TPMTUMRU(mtu, mru); err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"+mschap-v2\nipcp-accept-local\nipcp-accept-remote\nnoccp\nnovj\nauth\nmtu %d\nmru %d\nproxyarp\nlcp-echo-failure 4\nlcp-echo-interval 30\nconnect-delay 5000\nms-dns 1.1.1.1\nms-dns 8.8.8.8\n",
		mtu, mru,
	), nil
}

// ApplyL2TPOptions updates only the managed options file used at the next
// PPP handshake. No DB access, service restart or IPsec reload is required.
func ApplyL2TPOptions() error {
	data, err := os.ReadFile("/etc/x-ui/vpn-ui-firewall.env")
	if err != nil {
		return err
	}
	if !strings.Contains("\n"+string(data), "\nL2TP_ENABLED=true\n") {
		return errors.New("L2TP 未启用")
	}
	secure := strings.Contains("\n"+string(data), "\nL2TP_IPSEC_ENABLED=true\n")
	profile, err := loadL2TPPerformanceConfig()
	if err != nil {
		return err
	}
	mtu, mru := profile.effective(secure)
	const path = "/etc/ppp/options.xl2tpd"
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content, err := updatePPPSize(string(old), mtu, mru)
	if err != nil {
		return err
	}
	if _, err = writeManagedFileIfChanged(path, content, 0600); err != nil {
		return err
	}
	if err = validatePPPOptions(); err != nil {
		if restoreErr := atomicWriteFile(path, old, 0600); restoreErr != nil {
			return fmt.Errorf("PPP 校验失败 %v, 恢复失败 %w", err, restoreErr)
		}
		return err
	}
	return nil
}

func updatePPPSize(old string, mtu, mru int) (string, error) {
	if err := validateL2TPMTUMRU(mtu, mru); err != nil {
		return "", err
	}
	lines := strings.Split(old, "\n")
	counts := make(map[string]int)
	for index, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		key := fields[0]
		counts[key]++
		if key == "mtu" || key == "mru" {
			if len(fields) != 2 {
				return "", errors.New("PPP MTU/MRU 格式不明确")
			}
			size := mtu
			if key == "mru" {
				size = mru
			}
			lines[index] = fmt.Sprintf("%s %d", key, size)
		}
	}
	if counts["mtu"] != 1 || counts["mru"] != 1 || counts["+mschap-v2"] == 0 || counts["auth"] == 0 {
		return "", errors.New("无法确认 PPP 配置归属或 MTU/MRU 重复")
	}
	return strings.Join(lines, "\n"), nil
}
