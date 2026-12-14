package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"x-ui/util/json_util"
	"x-ui/xray"
)

type Protocol string

const (
	VMess       Protocol = "vmess"
	VLESS       Protocol = "vless"
	Dokodemo    Protocol = "Dokodemo-door"
	Http        Protocol = "http"
	Trojan      Protocol = "trojan"
	Shadowsocks Protocol = "shadowsocks"
	L2TP        Protocol = "l2tp"
	IKEv2       Protocol = "ikev2"
)

type User struct {
	Id       int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type Inbound struct {
	Id         int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	UserId     int    `json:"-"`
	Up         int64  `json:"up" form:"up"`
	Down       int64  `json:"down" form:"down"`
	Total      int64  `json:"total" form:"total"`
	Remark     string `json:"remark" form:"remark"`
	Enable     bool   `json:"enable" form:"enable"`
	ExpiryTime int64  `json:"expiryTime" form:"expiryTime"`

	// config part
	Listen         string   `json:"listen" form:"listen"`
	Port           int      `json:"port" form:"port" gorm:"unique"`
	Protocol       Protocol `json:"protocol" form:"protocol"`
	Settings       string   `json:"settings" form:"settings"`
	StreamSettings string   `json:"streamSettings" form:"streamSettings"`
	Tag            string   `json:"tag" form:"tag" gorm:"unique"`
	Sniffing       string   `json:"sniffing" form:"sniffing"`
}

func (i *Inbound) IsVPNProtocol() bool {
	return i.Protocol == L2TP || i.Protocol == IKEv2
}

// xraySettingsWithStatsIdentity adds a stable, internal Xray email to protocols
// that support per-user statistics. It changes only the generated runtime
// config; the credentials/settings stored in the database remain untouched.
func (i *Inbound) xraySettingsWithStatsIdentity() json_util.RawMessage {
	raw := json_util.RawMessage(i.Settings)
	var settings map[string]interface{}
	if err := json.Unmarshal(raw, &settings); err != nil || settings == nil {
		return raw
	}

	changed := false
	setEmail := func(user map[string]interface{}, index int) {
		if email, ok := user["email"].(string); ok && strings.TrimSpace(email) != "" {
			return
		}
		inboundID := i.Id
		if inboundID <= 0 {
			inboundID = i.Port
		}
		user["email"] = fmt.Sprintf("vpnui-inbound-%d-client-%d@local", inboundID, index)
		changed = true
	}

	switch i.Protocol {
	case VMess, VLESS, Trojan:
		clients, ok := settings["clients"].([]interface{})
		if !ok || len(clients) == 0 {
			clients, _ = settings["users"].([]interface{})
		}
		for index, value := range clients {
			if user, ok := value.(map[string]interface{}); ok {
				setEmail(user, index)
			}
		}
	case Shadowsocks:
		clients, ok := settings["clients"].([]interface{})
		if !ok || len(clients) == 0 {
			clients, _ = settings["users"].([]interface{})
		}
		if len(clients) > 0 {
			for index, value := range clients {
				if user, ok := value.(map[string]interface{}); ok {
					setEmail(user, index)
				}
			}
		} else {
			setEmail(settings, 0)
		}
	}

	if !changed {
		return raw
	}
	encoded, err := json.Marshal(settings)
	if err != nil {
		return raw
	}
	return json_util.RawMessage(encoded)
}

func (i *Inbound) GenXrayInboundConfig() *xray.InboundConfig {
	listen := i.Listen
	if listen != "" {
		listen = fmt.Sprintf("\"%v\"", listen)
	}
	return &xray.InboundConfig{
		Listen:         json_util.RawMessage(listen),
		Port:           i.Port,
		Protocol:       string(i.Protocol),
		Settings:       i.xraySettingsWithStatsIdentity(),
		StreamSettings: json_util.RawMessage(i.StreamSettings),
		Tag:            i.Tag,
		Sniffing:       json_util.RawMessage(i.Sniffing),
	}
}

type Setting struct {
	Id    int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Key   string `json:"key" form:"key"`
	Value string `json:"value" form:"value"`
}
