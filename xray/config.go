package xray

import (
	"bytes"
	"encoding/json"
	"x-ui/util/json_util"
)

type Config struct {
	LogConfig       json_util.RawMessage `json:"log"`
	RouterConfig    json_util.RawMessage `json:"routing"`
	DNSConfig       json_util.RawMessage `json:"dns"`
	InboundConfigs  []InboundConfig      `json:"inbounds"`
	OutboundConfigs json_util.RawMessage `json:"outbounds"`
	Transport       json_util.RawMessage `json:"transport"`
	Policy          json_util.RawMessage `json:"policy"`
	API             json_util.RawMessage `json:"api"`
	Stats           json_util.RawMessage `json:"stats"`
	Reverse         json_util.RawMessage `json:"reverse"`
	FakeDNS         json_util.RawMessage `json:"fakeDns"`
}

func (c *Config) Equals(other *Config) bool {
	if len(c.InboundConfigs) != len(other.InboundConfigs) {
		return false
	}
	for i, inbound := range c.InboundConfigs {
		if !inbound.Equals(&other.InboundConfigs[i]) {
			return false
		}
	}
	if !bytes.Equal(c.LogConfig, other.LogConfig) {
		return false
	}
	if !bytes.Equal(c.RouterConfig, other.RouterConfig) {
		return false
	}
	if !bytes.Equal(c.DNSConfig, other.DNSConfig) {
		return false
	}
	if !bytes.Equal(c.OutboundConfigs, other.OutboundConfigs) {
		return false
	}
	if !bytes.Equal(c.Transport, other.Transport) {
		return false
	}
	if !bytes.Equal(c.Policy, other.Policy) {
		return false
	}
	if !bytes.Equal(c.API, other.API) {
		return false
	}
	if !bytes.Equal(c.Stats, other.Stats) {
		return false
	}
	if !bytes.Equal(c.Reverse, other.Reverse) {
		return false
	}
	if !bytes.Equal(c.FakeDNS, other.FakeDNS) {
		return false
	}
	return true

}

// EnableUserTrafficStats preserves the existing Xray policy and enables
// per-user traffic counters at level 0. Xray inbound users default to level 0.
func (c *Config) EnableUserTrafficStats() error {
	policy := make(map[string]json.RawMessage)
	if len(c.Policy) > 0 {
		if err := json.Unmarshal(c.Policy, &policy); err != nil {
			return err
		}
	}
	if policy == nil {
		policy = make(map[string]json.RawMessage)
	}
	levels := make(map[string]json.RawMessage)
	if raw := policy["levels"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &levels); err != nil {
			return err
		}
	}
	if levels == nil {
		levels = make(map[string]json.RawMessage)
	}
	// Existing inbound clients may use non-zero levels in custom templates.
	// Enable the same counters on every configured level without discarding
	// any administrator-defined timeout or handshake values.
	for key, raw := range levels {
		level := make(map[string]interface{})
		if err := json.Unmarshal(raw, &level); err != nil {
			return err
		}
		if level == nil {
			level = make(map[string]interface{})
		}
		level["statsUserUplink"] = true
		level["statsUserDownlink"] = true
		encodedLevel, err := json.Marshal(level)
		if err != nil {
			return err
		}
		levels[key] = encodedLevel
	}
	levelZero := make(map[string]interface{})
	if raw := levels["0"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &levelZero); err != nil {
			return err
		}
	}
	if levelZero == nil {
		levelZero = make(map[string]interface{})
	}
	levelZero["statsUserUplink"] = true
	levelZero["statsUserDownlink"] = true
	encodedLevel, err := json.Marshal(levelZero)
	if err != nil {
		return err
	}
	levels["0"] = encodedLevel
	encodedLevels, err := json.Marshal(levels)
	if err != nil {
		return err
	}
	policy["levels"] = encodedLevels

	encodedPolicy, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	c.Policy = json_util.RawMessage(encodedPolicy)
	return nil
}

