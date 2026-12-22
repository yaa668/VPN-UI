package vpn

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"x-ui/database"
	"x-ui/database/model"
)

const vpnTrafficSnapshotKey = "vpn_inbound_traffic_snapshot_v1"

type vpnFirewallCounters struct {
	BootID        string `json:"bootId"`
	Generation    string `json:"generation,omitempty"`
	L2TPUpload    uint64 `json:"l2tpUpload"`
	L2TPDownload  uint64 `json:"l2tpDownload"`
	IKEv2Upload   uint64 `json:"ikev2Upload"`
	IKEv2Download uint64 `json:"ikev2Download"`
}

// parseVPNFirewallCounters reads the byte counters of the ACCEPT rules already
// installed by vpn/firewall.sh. Client-to-WAN bytes are uploads; WAN-to-client
// bytes are downloads. This avoids relying on short-lived PPP/IPsec interfaces.
func parseVPNFirewallCounters(output, wanInterface string) (vpnFirewallCounters, error) {
	var counters vpnFirewallCounters
	if strings.TrimSpace(wanInterface) == "" {
		return counters, errors.New("无法识别服务器公网网卡，不能采集 VPN 流量")
	}

	chainFound := false
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "Chain VPN-UI-FORWARD") {
			chainFound = true
			continue
		}

		fields := strings.Fields(line)
		// iptables -nvx -L columns:
		// pkts bytes target prot opt in out source destination
		if len(fields) < 9 || fields[2] != "ACCEPT" {
			continue
		}
		bytes, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue // Skip the column header and non-counter lines.
		}

		inInterface, outInterface := fields[5], fields[6]
		source, destination := fields[7], fields[8]

		switch {
		case source == l2tpSubnet && inInterface == "ppp+" && outInterface == wanInterface:
			counters.L2TPUpload += bytes
		case destination == l2tpSubnet && inInterface == wanInterface && outInterface == "ppp+":
			counters.L2TPDownload += bytes
		case source == ikev2Subnet && outInterface == wanInterface:
			counters.IKEv2Upload += bytes
		case destination == ikev2Subnet && inInterface == wanInterface:
			counters.IKEv2Download += bytes
		}
	}

	if !chainFound {
		return counters, errors.New("VPN-UI-FORWARD 防火墙链不存在，请先应用 VPN 协议配置")
	}
	return counters, nil
}

func firewallGeneration() string {
	data, _ := os.ReadFile("/run/vpn-ui-fw/generation")
	return strings.TrimSpace(string(data))
}

// resetTrafficCounterSnapshot is called only when the firewall
// script rebuilds the managed chain and clears its packet counters.
func (m *Manager) resetTrafficCounterSnapshot() {
	bootID, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	snapshot, err := json.Marshal(vpnFirewallCounters{Generation: firewallGeneration(), BootID: strings.TrimSpace(string(bootID))})
	if err == nil {
		_ = m.setSetting(vpnTrafficSnapshotKey, string(snapshot))
	}
}

func trafficCounterDelta(current, previous uint64) int64 {
	delta := current
	if current >= previous {
		delta = current - previous
	}
	maxInt64 := uint64(^uint64(0) >> 1)
	if delta > maxInt64 {
		return int64(maxInt64)
	}
	return int64(delta)
}

// CollectInboundTraffic adds the new VPN firewall-counter bytes to the
// corresponding inbound totals. The last sample is persisted in the same
// transaction, so restarts and counter resets do not repeatedly add old bytes.
func (m *Manager) CollectInboundTraffic() error {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	return m.collectInboundTraffic()
}

func (m *Manager) collectInboundTraffic() error {
	db := database.GetDB()
	var inbounds []model.Inbound
	if err := db.Select("id", "protocol").Where("protocol IN ?", []string{string(model.L2TP), string(model.IKEv2)}).Find(&inbounds).Error; err != nil {
		return err
	}
	if len(inbounds) == 0 {
		return nil
	}

	wanInterface := detectWANInterface()
	output, err := runCommand(4*time.Second, "iptables", "-w", "2", "-t", "filter", "-nvx", "-L", "VPN-UI-FORWARD")
	if err != nil {
		return fmt.Errorf("读取 VPN 防火墙流量计数失败: %s: %w", strings.TrimSpace(string(output)), err)
	}
	current, err := parseVPNFirewallCounters(string(output), wanInterface)
	if err != nil {
		return err
	}
	current.Generation = firewallGeneration()
	if bootID, readErr := os.ReadFile("/proc/sys/kernel/random/boot_id"); readErr == nil {
		current.BootID = strings.TrimSpace(string(bootID))
	}

	return db.Transaction(func(tx *gorm.DB) error {
		var setting model.VPNSetting
		settingErr := tx.Where("key = ?", vpnTrafficSnapshotKey).First(&setting).Error
		if settingErr != nil && !database.IsNotFound(settingErr) {
			return settingErr
		}

		var previous vpnFirewallCounters
		if settingErr == nil && setting.Value != "" {
			if err := json.Unmarshal([]byte(setting.Value), &previous); err != nil {
				return fmt.Errorf("读取 VPN 流量采集记录失败: %w", err)
			}
			// Firewall counters are reset on reboot. A new boot ID means the
			// current counters belong to a fresh counter generation.
			if (current.BootID != "" && previous.BootID != current.BootID) ||
				(current.Generation != "" && previous.Generation != current.Generation) {
				previous = vpnFirewallCounters{}
			}
		}

		if settingErr == nil && current == previous { return nil }
		deltas := vpnFirewallCounters{
			L2TPUpload:   uint64(trafficCounterDelta(current.L2TPUpload, previous.L2TPUpload)),
			L2TPDownload: uint64(trafficCounterDelta(current.L2TPDownload, previous.L2TPDownload)),
			IKEv2Upload:  uint64(trafficCounterDelta(current.IKEv2Upload, previous.IKEv2Upload)),
			IKEv2Download: uint64(trafficCounterDelta(current.IKEv2Download, previous.IKEv2Download)),
		}

		inboundByProtocol := make(map[model.Protocol]model.Inbound, len(inbounds))
		for _, inbound := range inbounds {
			if _, exists := inboundByProtocol[inbound.Protocol]; exists {
				return fmt.Errorf("检测到多条 %s 入站，无法安全归属 VPN 流量", inbound.Protocol)
			}
			inboundByProtocol[inbound.Protocol] = inbound
		}

		applyDelta := func(protocol model.Protocol, up, down uint64) error {
			if up == 0 && down == 0 {
				return nil
			}
			inbound, exists := inboundByProtocol[protocol]
			if !exists {
				return nil
			}
			return tx.Model(&model.Inbound{}).Where("id = ?", inbound.Id).Updates(map[string]interface{}{
				"up":   gorm.Expr("up + ?", int64(up)),
				"down": gorm.Expr("down + ?", int64(down)),
			}).Error
		}

		if err := applyDelta(model.L2TP, deltas.L2TPUpload, deltas.L2TPDownload); err != nil {
			return err
		}
		if err := applyDelta(model.IKEv2, deltas.IKEv2Upload, deltas.IKEv2Download); err != nil {
			return err
		}

		snapshot, err := json.Marshal(current)
		if err != nil {
			return err
		}
		if database.IsNotFound(settingErr) {
			return tx.Create(&model.VPNSetting{Key: vpnTrafficSnapshotKey, Value: string(snapshot)}).Error
		}
		setting.Value = string(snapshot)
		return tx.Save(&setting).Error
	})
}
