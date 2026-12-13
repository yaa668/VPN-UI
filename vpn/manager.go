package vpn

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"x-ui/database"
	"x-ui/database/model"
)

type UserInput struct {
	ID           uint   `json:"id" form:"id"`
	Username     string `json:"username" form:"username"`
	Password     string `json:"password" form:"password"`
	PSK          string `json:"psk" form:"psk"`
	Enabled      bool   `json:"enabled" form:"enabled"`
	L2TPEnabled  bool   `json:"l2tpEnabled" form:"l2tpEnabled"`
	IKEv2Enabled bool   `json:"ikev2Enabled" form:"ikev2Enabled"`
	ExpiryTime   int64  `json:"expiryTime" form:"expiryTime"`
	TotalBytes   int64  `json:"totalBytes" form:"totalBytes"`
}

type UserView struct {
	ID             uint      `json:"id" form:"id"`
	Username       string    `json:"username" form:"username"`
	Enabled        bool      `json:"enabled" form:"enabled"`
	L2TPEnabled    bool      `json:"l2tpEnabled" form:"l2tpEnabled"`
	IKEv2Enabled   bool      `json:"ikev2Enabled" form:"ikev2Enabled"`
	HasPassword    bool      `json:"hasPassword"`
	HasPSK         bool      `json:"hasPsk"`
	ExpiryTime     int64     `json:"expiryTime" form:"expiryTime"`
	TotalBytes     int64     `json:"totalBytes" form:"totalBytes"`
	UploadBytes    int64     `json:"uploadBytes"`
	DownloadBytes  int64     `json:"downloadBytes"`
	CreatedAt      time.Time `json:"createdAt"`
}

type Settings struct {
	L2TPEnabled       bool   `json:"l2tpEnabled" form:"l2tpEnabled"`
	IKEv2Enabled      bool   `json:"ikev2Enabled" form:"ikev2Enabled"`
	L2TPPort          int    `json:"l2tpPort" form:"l2tpPort"`
	L2TPPSK           string `json:"l2tpPsk" form:"l2tpPsk"`
	ServerID          string `json:"serverId" form:"serverId"`
	ServerHost        string `json:"serverHost" form:"serverHost"`
	L2TPIPsecEnabled  bool   `json:"-" form:"-"`
	L2TPUsername      string `json:"-" form:"-"`
	L2TPPassword      string `json:"-" form:"-"`
	IKEv2Username     string `json:"-" form:"-"`
	IKEv2PSK          string `json:"-" form:"-"`
}

type L2TPInboundInput struct {
	Username     string `json:"username"`
	Password     string `json:"password"`
	PasswordSet  bool   `json:"passwordSet"`
	IPsecEnabled bool   `json:"ipsecEnabled"`
	PSK          string `json:"psk"`
	PSKSet       bool   `json:"pskSet"`
}

type L2TPInboundView struct {
	Username     string `json:"username"`
	PasswordSet  bool   `json:"passwordSet"`
	IPsecEnabled bool   `json:"ipsecEnabled"`
	PSKSet       bool   `json:"pskSet"`
}

type ServiceStatus struct {
	IPsecActive  bool   `json:"ipsecActive"`
	XL2TPDActive bool   `json:"xl2tpdActive"`
	IPsecUnit    string `json:"ipsecUnit"`
	LastCheck    int64  `json:"lastCheck"`
}

type Credentials struct {
	ID uint `json:"id"`
	Username string `json:"username"`
	Enabled bool `json:"enabled"`
	L2TPEnabled bool `json:"l2tpEnabled"`
	IKEv2Enabled bool `json:"ikev2Enabled"`
	ServerHost string `json:"serverHost"`
	ServerID string `json:"serverId"`
	LocalID string `json:"localId"`
	L2TPPort int `json:"l2tpPort"`
	L2TPPassword string `json:"l2tpPassword"`
	L2TPPSK string `json:"l2tpPsk"`
	IKEv2PSK string `json:"ikev2Psk"`
	ExpiryTime int64 `json:"expiryTime"`
}
type Manager struct{}

func NewManager() *Manager { return &Manager{} }

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,64}$`)
var secretPattern = regexp.MustCompile(`^[A-Za-z0-9!@#$%^&*()_+=.,:-]{8,128}$`)
var identityPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{1,127}$`)


// GetL2TPInboundCredentials returns only non-secret metadata for the inbound editor.
func (m *Manager) GetL2TPInboundCredentials(inboundID int) (L2TPInboundView, error) {
	var view L2TPInboundView
	if inboundID <= 0 {
		return view, errors.New("无效 L2TP 入站 ID")
	}
	var record model.VPNInboundCredential
	err := database.GetDB().First(&record, "inbound_id = ?", inboundID).Error
	if database.IsNotFound(err) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	view.Username = record.Username
	view.PasswordSet = record.PasswordCipher != ""
	view.IPsecEnabled = record.IPsecEnabled
	view.PSKSet = record.PSKCipher != ""
	return view, nil
}

// ValidateL2TPInboundCredentials checks credentials before an inbound is saved.
// Empty password / PSK fields are accepted on edit only when a saved value exists.
func validateRequiredCredential(label, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("请填写 L2TP %s", label)
	}
	if strings.ContainsAny(value, "\r\n\x00") {
		return fmt.Errorf("L2TP %s不能包含换行或空字符", label)
	}
	return nil
}

func (m *Manager) ValidateL2TPInboundCredentials(inboundID int, input L2TPInboundInput) error {
	input.Username = strings.TrimSpace(input.Username)
	if err := validateRequiredCredential("用户名", input.Username); err != nil {
		return err
	}
	var existing model.VPNInboundCredential
	err := database.GetDB().First(&existing, "inbound_id = ?", inboundID).Error
	if err != nil && !database.IsNotFound(err) {
		return err
	}
	if strings.TrimSpace(input.Password) != "" {
		if strings.ContainsAny(input.Password, "\r\n\x00") {
			return errors.New("L2TP 密码不能包含换行或空字符")
		}
	} else if database.IsNotFound(err) || existing.PasswordCipher == "" {
		return errors.New("请填写 L2TP 密码")
	}
	if input.IPsecEnabled {
		if input.PSK != "" {
			if !secretPattern.MatchString(input.PSK) {
				return errors.New("IPsec 共享密钥需为 8-128 位，不支持空格")
			}
		} else if database.IsNotFound(err) || existing.PSKCipher == "" {
			return errors.New("启用 IPsec 加密时必须填写共享密钥")
		}
	}
	return nil
}

// SaveL2TPInboundCredentials encrypts and stores the account configured in the
// inbound editor. Turning IPsec off clears its old PSK so plain L2TP is the default.
func (m *Manager) SaveL2TPInboundCredentials(inboundID int, input L2TPInboundInput) error {
	if err := m.ValidateL2TPInboundCredentials(inboundID, input); err != nil {
		return err
	}
	input.Username = strings.TrimSpace(input.Username)
	var record model.VPNInboundCredential
	err := database.GetDB().First(&record, "inbound_id = ?", inboundID).Error
	if err != nil && !database.IsNotFound(err) {
		return err
	}
	if database.IsNotFound(err) {
		record = model.VPNInboundCredential{InboundID: inboundID}
	}
	record.Username = input.Username
	if input.Password != "" {
		record.PasswordCipher, err = EncryptSecret(input.Password)
		if err != nil {
			return err
		}
	}
	record.IPsecEnabled = input.IPsecEnabled
	if input.IPsecEnabled {
		if input.PSK != "" {
			record.PSKCipher, err = EncryptSecret(input.PSK)
			if err != nil {
				return err
			}
		}
	} else {
		record.PSKCipher = ""
	}
	return database.GetDB().Save(&record).Error
}

func (m *Manager) DeleteL2TPInboundCredentials(inboundID int) error {
	if inboundID <= 0 {
		return nil
	}
	return database.GetDB().Delete(&model.VPNInboundCredential{}, "inbound_id = ?", inboundID).Error
}

func (m *Manager) GetIKEv2InboundCredentials(inboundID int) (L2TPInboundView, error) {
	var view L2TPInboundView
	if inboundID <= 0 {
		return view, errors.New("无效 IKEv2 入站 ID")
	}
	var record model.VPNInboundCredential
	err := database.GetDB().First(&record, "inbound_id = ?", inboundID).Error
	if database.IsNotFound(err) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	view.Username = record.Username
	view.PSKSet = record.PSKCipher != ""
	return view, nil
}

func (m *Manager) ValidateIKEv2InboundCredentials(inboundID int, input L2TPInboundInput) error {
	input.Username = strings.TrimSpace(input.Username)
	if !usernamePattern.MatchString(input.Username) {
		return errors.New("IKEv2 用户名必须为 3-64 位字母、数字、点、下划线或连字符")
	}
	var existing model.VPNInboundCredential
	err := database.GetDB().First(&existing, "inbound_id = ?", inboundID).Error
	if err != nil && !database.IsNotFound(err) {
		return err
	}
	if input.PSK != "" {
		if !secretPattern.MatchString(input.PSK) {
			return errors.New("IKEv2 PSK 需为 8-128 位，不支持空格")
		}
	} else if database.IsNotFound(err) || existing.PSKCipher == "" {
		return errors.New("请填写 IKEv2 PSK")
	}
	return nil
}

func (m *Manager) SaveIKEv2InboundCredentials(inboundID int, input L2TPInboundInput) error {
	if err := m.ValidateIKEv2InboundCredentials(inboundID, input); err != nil {
		return err
	}
	input.Username = strings.TrimSpace(input.Username)
	var record model.VPNInboundCredential
	err := database.GetDB().First(&record, "inbound_id = ?", inboundID).Error
	if err != nil && !database.IsNotFound(err) {
		return err
	}
	if database.IsNotFound(err) {
		record = model.VPNInboundCredential{InboundID: inboundID}
	}
	record.Username = input.Username
	record.PasswordCipher = ""
	record.IPsecEnabled = false
	if input.PSK != "" {
		record.PSKCipher, err = EncryptSecret(input.PSK)
		if err != nil {
			return err
		}
	}
	return database.GetDB().Save(&record).Error
}


func (m *Manager) ListUsers() ([]UserView, error) {
	var users []model.VPNUser
	if err := database.GetDB().Order("id desc").Find(&users).Error; err != nil {
		return nil, err
	}
	result := make([]UserView, 0, len(users))
	for _, u := range users {
		result = append(result, UserView{
			ID: u.ID, Username: u.Username, Enabled: u.Enabled,
			L2TPEnabled: u.L2TPEnabled, IKEv2Enabled: u.IKEv2Enabled,
			HasPassword: u.PasswordCipher != "", HasPSK: u.PSKCipher != "",
			ExpiryTime: u.ExpiryTime, TotalBytes: u.TotalBytes,
			UploadBytes: u.UploadBytes, DownloadBytes: u.DownloadBytes,
			CreatedAt: u.CreatedAt,
		})
	}
	return result, nil
}

func (m *Manager) GetCredentials(id uint) (Credentials, error) {
	var result Credentials
	if id == 0 {
		return result, errors.New("无效用户 ID")
	}
	var user model.VPNUser
	if err := database.GetDB().First(&user, id).Error; err != nil {
		return result, err
	}
	settings, err := m.GetSettings()
	if err != nil {
		return result, err
	}
	result = Credentials{
		ID: user.ID,
		Username: user.Username,
		Enabled: user.Enabled,
		L2TPEnabled: user.L2TPEnabled,
		IKEv2Enabled: user.IKEv2Enabled,
		ServerHost: settings.ServerHost,
		ServerID: settings.ServerID,
		LocalID: user.Username + "@" + settings.ServerID,
		L2TPPort: settings.L2TPPort,
		ExpiryTime: user.ExpiryTime,
	}
	if user.L2TPEnabled {
		result.L2TPPassword, err = DecryptSecret(user.PasswordCipher)
		if err != nil { return Credentials{}, err }
		if settings.L2TPIPsecEnabled {
			result.L2TPPSK = settings.L2TPPSK
		}
	}
	if user.IKEv2Enabled {
		result.IKEv2PSK, err = DecryptSecret(user.PSKCipher)
		if err != nil { return Credentials{}, err }
	}
	return result, nil
}
func (m *Manager) SaveUser(in UserInput) error {
	in.Username = strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(in.Username) {
		return errors.New("用户名必须为 3-64 位字母、数字、点、下划线或连字符")
	}
	if !in.L2TPEnabled && !in.IKEv2Enabled {
		return errors.New("至少选择一种协议")
	}
	db := database.GetDB()
	user := &model.VPNUser{}
	if in.ID > 0 {
		if err := db.First(user, in.ID).Error; err != nil {
			return err
		}
	} else {
		err := db.Where("username = ?", in.Username).First(user).Error
		if err != nil && !database.IsNotFound(err) {
			return err
		}
		if database.IsNotFound(err) {
			user = &model.VPNUser{Username: in.Username, Enabled: true}
		}
	}
	user.Username = in.Username
	user.Enabled = in.Enabled
	user.L2TPEnabled = in.L2TPEnabled
	user.IKEv2Enabled = in.IKEv2Enabled
	user.ExpiryTime = in.ExpiryTime
	user.TotalBytes = in.TotalBytes

	if in.Password != "" {
		if !secretPattern.MatchString(in.Password) {
			return errors.New("L2TP 密码需为 8-128 位，不支持空格")
		}
		enc, err := EncryptSecret(in.Password)
		if err != nil { return err }
		user.PasswordCipher = enc
	}
	if in.PSK != "" {
		if !secretPattern.MatchString(in.PSK) {
			return errors.New("IKEv2 PSK 需为 8-128 位，不支持空格")
		}
		enc, err := EncryptSecret(in.PSK)
		if err != nil { return err }
		user.PSKCipher = enc
	}
	if user.L2TPEnabled && user.PasswordCipher == "" {
		return errors.New("启用 L2TP 时必须设置密码")
	}
	if user.IKEv2Enabled && user.PSKCipher == "" {
		return errors.New("启用 IKEv2 时必须设置 PSK")
	}
	if err := db.Save(user).Error; err != nil {
		return err
	}
	if err := m.applyIfEnabled(); err != nil {
		return fmt.Errorf("VPN 用户已保存，但服务端认证配置同步失败: %w", err)
	}
	return nil
}

func (m *Manager) DeleteUser(id uint) error {
	if id == 0 {
		return errors.New("无效用户 ID")
	}
	if err := database.GetDB().Delete(&model.VPNUser{}, id).Error; err != nil {
		return err
	}
	if err := m.applyIfEnabled(); err != nil {
		return fmt.Errorf("VPN 用户已删除，但服务端认证配置同步失败: %w", err)
	}
	return nil
}

func (m *Manager) SetUserEnabled(id uint, enabled bool) error {
	if id == 0 {
		return errors.New("无效用户 ID")
	}
	if err := database.GetDB().Model(&model.VPNUser{}).Where("id = ?", id).Update("enabled", enabled).Error; err != nil {
		return err
	}
	if err := m.applyIfEnabled(); err != nil {
		return fmt.Errorf("VPN 用户状态已更新，但服务端认证配置同步失败: %w", err)
	}
	return nil
}

// applyIfEnabled keeps PPP CHAP secrets and IPsec PSK configuration in sync
// whenever VPN credentials or user state change. It is a no-op while no VPN
// inbound is enabled, so users can be prepared before opening a listener.
func (m *Manager) applyIfEnabled() error {
	settings, err := m.GetSettings()
	if err != nil {
		return err
	}
	if !settings.L2TPEnabled && !settings.IKEv2Enabled {
		return nil
	}
	return m.Apply()
}

func (m *Manager) getSetting(key, fallback string) (string, error) {
	db := database.GetDB()
	var setting model.VPNSetting
	err := db.Where("key = ?", key).First(&setting).Error
	if database.IsNotFound(err) {
		setting = model.VPNSetting{Key: key, Value: fallback}
		if err = db.Create(&setting).Error; err != nil { return "", err }
		return fallback, nil
	}
	if err != nil { return "", err }
	return setting.Value, nil
}

func (m *Manager) setSetting(key, value string) error {
	db := database.GetDB()
	var setting model.VPNSetting
	err := db.Where("key = ?", key).First(&setting).Error
	if database.IsNotFound(err) {
		return db.Create(&model.VPNSetting{Key: key, Value: value}).Error
	}
	if err != nil { return err }
	setting.Value = value
	return db.Save(&setting).Error
}

func (m *Manager) GetSettings() (Settings, error) {
	var s Settings
	l2tp, err := m.getSetting("l2tp_enabled", "false")
	if err != nil { return s, err }
	ikev2, err := m.getSetting("ikev2_enabled", "false")
	if err != nil { return s, err }
	serverID, err := m.getSetting("ikev2_server_id", "vpn-ui-server")
	if err != nil { return s, err }
	host, err := m.getSetting("vpn_server_host", "")
	if err != nil { return s, err }
	pskCipher, err := m.getSetting("l2tp_psk_cipher", "")
	if err != nil { return s, err }
	if pskCipher == "" {
		psk, genErr := generateSecret(24)
		if genErr != nil { return s, genErr }
		pskCipher, err = EncryptSecret(psk)
		if err != nil { return s, err }
		if err = m.setSetting("l2tp_psk_cipher", pskCipher); err != nil { return s, err }
		s.L2TPPSK = psk
	} else {
		s.L2TPPSK, err = DecryptSecret(pskCipher)
		if err != nil { return s, err }
	}
	s.L2TPEnabled = l2tp == "true"
	s.IKEv2Enabled = ikev2 == "true"
	s.L2TPPort = 1701
	s.ServerID = serverID
	s.ServerHost = host

	// Once VPN entries exist in the unified inbound list, that list is the
	// source of truth for protocol enablement and the L2TP listening port.
	inboundMode, err := m.getSetting("vpn_inbound_mode", "false")
	if err != nil {
		return s, err
	}
	if inboundMode == "true" {
		s.L2TPEnabled = false
		s.IKEv2Enabled = false
		s.L2TPIPsecEnabled = false
		var inbounds []model.Inbound
		if err = database.GetDB().Where("protocol IN ?", []string{string(model.L2TP), string(model.IKEv2)}).Find(&inbounds).Error; err != nil {
			return s, err
		}
		now := time.Now().Unix() * 1000
		for _, inbound := range inbounds {
			if !inbound.Enable || (inbound.ExpiryTime > 0 && inbound.ExpiryTime <= now) || (inbound.Total > 0 && inbound.Up+inbound.Down >= inbound.Total) {
				continue
			}
			switch inbound.Protocol {
			case model.L2TP:
				s.L2TPEnabled = true
				s.L2TPPort = inbound.Port
				var credential model.VPNInboundCredential
				credErr := database.GetDB().First(&credential, "inbound_id = ?", inbound.Id).Error
				if credErr == nil {
					s.L2TPIPsecEnabled = credential.IPsecEnabled
					s.L2TPUsername = credential.Username
					s.L2TPPassword, err = DecryptSecret(credential.PasswordCipher)
					if err != nil {
						return s, fmt.Errorf("解密 L2TP 入站密码失败: %w", err)
					}
					if credential.IPsecEnabled {
						s.L2TPPSK, err = DecryptSecret(credential.PSKCipher)
						if err != nil {
							return s, fmt.Errorf("解密 L2TP IPsec 共享密钥失败: %w", err)
						}
					}
				} else if database.IsNotFound(credErr) {
					// Backward compatibility: existing inbound entries created before
					// per-inbound credentials used the global L2TP PSK and VPN user list.
					s.L2TPIPsecEnabled = true
				} else {
					return s, credErr
				}
			case model.IKEv2:
				s.IKEv2Enabled = true
				var credential model.VPNInboundCredential
				credErr := database.GetDB().First(&credential, "inbound_id = ?", inbound.Id).Error
				if credErr == nil {
					s.IKEv2Username = credential.Username
					s.IKEv2PSK, err = DecryptSecret(credential.PSKCipher)
					if err != nil {
						return s, fmt.Errorf("解密 IKEv2 入站 PSK 失败: %w", err)
					}
				} else if !database.IsNotFound(credErr) {
					return s, credErr
				}
			}
		}
	} else {
		s.L2TPIPsecEnabled = s.L2TPEnabled
	}
	return s, nil
}

func (m *Manager) UseInboundManagement() error {
	return m.setSetting("vpn_inbound_mode", "true")
}

func (m *Manager) IsInboundManagementEnabled() bool {
	value, err := m.getSetting("vpn_inbound_mode", "false")
	return err == nil && value == "true"
}

func (m *Manager) SaveSettings(s Settings) error {
	s.ServerID = strings.TrimSpace(s.ServerID)
	s.ServerHost = strings.TrimSpace(s.ServerHost)
	if s.ServerID == "" || !identityPattern.MatchString(s.ServerID) {
		return errors.New("IKEv2 服务器标识格式不正确")
	}
	if s.ServerHost != "" && !regexp.MustCompile(`^[A-Za-z0-9.:-]{1,253}$`).MatchString(s.ServerHost) {
		return errors.New("服务器地址只能填写域名或 IP，不要包含协议头和路径")
	}
	if s.L2TPPSK != "" {
		if !secretPattern.MatchString(s.L2TPPSK) { return errors.New("L2TP PSK 需为 8-128 位，不支持空格") }
		enc, err := EncryptSecret(s.L2TPPSK)
		if err != nil { return err }
		if err = m.setSetting("l2tp_psk_cipher", enc); err != nil { return err }
	}
	values := map[string]string{
		"l2tp_enabled": fmt.Sprint(s.L2TPEnabled),
		"ikev2_enabled": fmt.Sprint(s.IKEv2Enabled),
		"ikev2_server_id": s.ServerID,
		"vpn_server_host": s.ServerHost,
	}
	for k, v := range values {
		if err := m.setSetting(k, v); err != nil {
			return err
		}
	}
	if err := m.applyIfEnabled(); err != nil {
		return fmt.Errorf("VPN 服务器参数已保存，但服务配置同步失败: %w", err)
	}
	return nil
}

func generateSecret(bytes int) (string, error) {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (m *Manager) Status() ServiceStatus {
	status := ServiceStatus{LastCheck: time.Now().Unix()}
	if active, unit := serviceActive("strongswan-starter", "strongswan"); active {
		status.IPsecActive, status.IPsecUnit = true, unit
	}
	status.XL2TPDActive, _ = serviceActive("xl2tpd")
	return status
}

func serviceActive(units ...string) (bool, string) {
	for _, unit := range units {
		out, err := exec.Command("systemctl", "is-active", unit).CombinedOutput()
		if err == nil && strings.TrimSpace(string(out)) == "active" { return true, unit }
	}
	return false, ""
}

func (m *Manager) Apply() error {
	if os.Geteuid() != 0 {
		return errors.New("应用 VPN 配置需要 root 权限")
	}
	settings, err := m.GetSettings()
	if err != nil {
		return err
	}
	ipsecEnabled := settings.IKEv2Enabled || (settings.L2TPEnabled && settings.L2TPIPsecEnabled)
	if ipsecEnabled {
		if _, err := exec.LookPath("ipsec"); err != nil {
			return errors.New("启用 IPsec 时未检测到 strongSwan，请先运行项目 install.sh")
		}
	}
	var users []model.VPNUser
	if err = database.GetDB().Find(&users).Error; err != nil { return err }

	var conf strings.Builder
	conf.WriteString("# Managed by VPN-UI. Do not edit this block manually.\n")
	if settings.L2TPEnabled && settings.L2TPIPsecEnabled {
		conf.WriteString("\nconn vpn-ui-l2tp\n")
		conf.WriteString("    keyexchange=ikev1\n    authby=secret\n    type=transport\n")
		if settings.L2TPPort < 1 || settings.L2TPPort > 65535 {
			return fmt.Errorf("L2TP 入站端口无效: %d", settings.L2TPPort)
		}
		conf.WriteString("    left=%defaultroute\n")
		conf.WriteString(fmt.Sprintf("    leftprotoport=17/%d\n", settings.L2TPPort))
		conf.WriteString("    right=%any\n    rightprotoport=17/%any\n")
		conf.WriteString("    ike=aes256-sha256-modp2048,aes128-sha256-modp2048,aes256-sha1-modp2048,aes128-sha1-modp2048,aes128-sha1-modp1024\n")
		conf.WriteString("    esp=aes256-sha256,aes128-sha256,aes256-sha1,aes128-sha1\n")
		conf.WriteString("    dpdaction=clear\n    dpddelay=30s\n    dpdtimeout=120s\n    rekey=no\n    forceencaps=yes\n    auto=add\n")
	}
	if settings.IKEv2Enabled {
		conf.WriteString("\nconn vpn-ui-ikev2\n")
		conf.WriteString("    keyexchange=ikev2\n    type=tunnel\n")
		conf.WriteString("    left=%defaultroute\n")
		conf.WriteString(fmt.Sprintf("    leftid=@%s\n", settings.ServerID))
		conf.WriteString("    leftauth=psk\n    right=%any\n    rightid=%any\n    rightauth=psk\n")
		conf.WriteString("    rightsourceip=10.20.0.0/24\n    leftsubnet=0.0.0.0/0\n    rightdns=1.1.1.1,8.8.8.8\n")
		conf.WriteString("    ike=aes256-sha256-modp2048\n    esp=aes256-sha256\n")
		conf.WriteString("    dpdaction=clear\n    dpddelay=30s\n    dpdtimeout=120s\n    rekey=no\n    fragmentation=yes\n    forceencaps=yes\n    auto=add\n")
	}

	var secrets strings.Builder
	secrets.WriteString("# Managed by VPN-UI. Do not edit this block manually.\n")
	if settings.L2TPEnabled && settings.L2TPIPsecEnabled {
		if settings.L2TPPSK == "" {
			return errors.New("启用 L2TP IPsec 时缺少共享密钥")
		}
		secrets.WriteString(fmt.Sprintf(": PSK %q\n", settings.L2TPPSK))
	}
	if settings.IKEv2Enabled {
		ikev2Secrets := make(map[string]string)
		for _, user := range users {
			if !user.Enabled || (user.ExpiryTime > 0 && user.ExpiryTime <= time.Now().Unix()*1000) || !user.IKEv2Enabled {
				continue
			}
			psk, decErr := DecryptSecret(user.PSKCipher)
			if decErr != nil {
				return fmt.Errorf("解密用户 %s 的 IKEv2 PSK 失败: %w", user.Username, decErr)
			}
			ikev2Secrets[user.Username+"@"+settings.ServerID] = psk
		}
		if settings.IKEv2Username != "" && settings.IKEv2PSK != "" {
			ikev2Secrets[settings.IKEv2Username+"@"+settings.ServerID] = settings.IKEv2PSK
		}
		ikev2Names := make([]string, 0, len(ikev2Secrets))
		for username := range ikev2Secrets {
			ikev2Names = append(ikev2Names, username)
		}
		sort.Strings(ikev2Names)
		for _, username := range ikev2Names {
			secrets.WriteString(fmt.Sprintf("@%s %s : PSK %q\n", settings.ServerID, username, ikev2Secrets[username]))
		}
	}

	if err = ensureInclude("/etc/ipsec.conf", "include /etc/ipsec.d/*.conf"); err != nil { return err }
	if err = ensureInclude("/etc/ipsec.secrets", "include /etc/ipsec.d/*.secrets"); err != nil { return err }
	if err = writeManagedFile("/etc/ipsec.d/vpn-ui.conf", conf.String(), 0644); err != nil { return err }
	if err = writeManagedFile("/etc/ipsec.d/vpn-ui.secrets", secrets.String(), 0600); err != nil { return err }

	if settings.L2TPEnabled {
		if _, err = exec.LookPath("xl2tpd"); err != nil {
			return errors.New("未检测到 xl2tpd，请先运行项目 install.sh")
		}
		if out, enableErr := exec.Command("systemctl", "enable", "xl2tpd").CombinedOutput(); enableErr != nil {
			return fmt.Errorf("启用 xl2tpd 开机启动失败: %s", strings.TrimSpace(string(out)))
		}
		managed, getErr := m.getSetting("l2tp_managed", "false")
		if getErr != nil { return getErr }
		if managed != "true" {
			wasActive, _ := serviceActive("xl2tpd")
			if err = m.setSetting("l2tp_was_active", fmt.Sprint(wasActive)); err != nil { return err }
		}
		xl2tpd := fmt.Sprintf("[global]\nport = %d\n\n[lns default]\nip range = 10.10.0.10-10.10.0.200\nlocal ip = 10.10.0.1\nrequire chap = yes\nrefuse pap = yes\nrequire authentication = yes\nname = vpn-ui-l2tp\npppoptfile = /etc/ppp/options.xl2tpd\nlength bit = yes\n", settings.L2TPPort)
		pppOptions := "ipcp-accept-local\nipcp-accept-remote\nms-dns 1.1.1.1\nms-dns 8.8.8.8\nname vpn-ui-l2tp\nrequire-mschap-v2\nrefuse-pap\nrefuse-chap\nrefuse-mschap\nnoccp\nauth\nmtu 1280\nmru 1280\nlock\nconnect-delay 5000\n"
		if err = writeManagedFile("/etc/xl2tpd/xl2tpd.conf", xl2tpd, 0644); err != nil { return err }
		if err = writeManagedFile("/etc/ppp/options.xl2tpd", pppOptions, 0600); err != nil { return err }
		chapUsers := make(map[string]string)
		for _, user := range users {
			if !user.Enabled || (user.ExpiryTime > 0 && user.ExpiryTime <= time.Now().Unix()*1000) || !user.L2TPEnabled {
				continue
			}
			password, decErr := DecryptSecret(user.PasswordCipher)
			if decErr != nil {
				return fmt.Errorf("解密用户 %s 的 L2TP 密码失败: %w", user.Username, decErr)
			}
			chapUsers[user.Username] = password
		}
		if settings.L2TPUsername != "" && settings.L2TPPassword != "" {
			chapUsers[settings.L2TPUsername] = settings.L2TPPassword
		}
		chapNames := make([]string, 0, len(chapUsers))
		for username := range chapUsers {
			chapNames = append(chapNames, username)
		}
		sort.Strings(chapNames)
		var chap strings.Builder
		for _, username := range chapNames {
			chap.WriteString(fmt.Sprintf("%s vpn-ui-l2tp %s *\n", quotePPPSecretField(username), quotePPPSecretField(chapUsers[username])))
		}
		if err = replaceManagedBlock("/etc/ppp/chap-secrets", "VPN-UI BEGIN", "VPN-UI END", chap.String(), 0600); err != nil {
			return err
		}
		if err = m.setSetting("l2tp_managed", "true"); err != nil { return err }
	} else {
		managed, getErr := m.getSetting("l2tp_managed", "false")
		if getErr != nil { return getErr }
		if managed == "true" {
			_ = exec.Command("systemctl", "stop", "xl2tpd").Run()
			if err = restoreManagedFile("/etc/xl2tpd/xl2tpd.conf"); err != nil { return err }
			if err = restoreManagedFile("/etc/ppp/options.xl2tpd"); err != nil { return err }
			if err = removeManagedBlock("/etc/ppp/chap-secrets", "VPN-UI BEGIN", "VPN-UI END"); err != nil { return err }
			wasActive, _ := m.getSetting("l2tp_was_active", "false")
			if wasActive == "true" {
				if out, enableErr := exec.Command("systemctl", "enable", "xl2tpd").CombinedOutput(); enableErr != nil {
					return fmt.Errorf("恢复原 xl2tpd 服务开机启动失败: %s", strings.TrimSpace(string(out)))
				}
				if err = restartUnit("xl2tpd"); err != nil { return err }
			} else {
				_ = exec.Command("systemctl", "disable", "xl2tpd").Run()
			}
			if err = m.setSetting("l2tp_managed", "false"); err != nil { return err }
		}
	}

	if ipsecEnabled {
		if err = restartUnit("strongswan-starter", "strongswan"); err != nil {
			return err
		}
	} else {
		_ = exec.Command("systemctl", "stop", "strongswan-starter").Run()
		_ = exec.Command("systemctl", "stop", "strongswan").Run()
	}
	if settings.L2TPEnabled {
		if err = restartUnit("xl2tpd"); err != nil {
			return err
		}
	}

	// Dedicated firewall chain allows VPN-UI to remove stale VPN ports without
	// touching firewall rules managed by the server administrator.
	l2tpPort := 0
	if settings.L2TPEnabled {
		l2tpPort = settings.L2TPPort
	}
	firewallConfig := fmt.Sprintf("IPSEC_ENABLED=%t\nL2TP_PORT=%d\n", ipsecEnabled, l2tpPort)
	if err = writeManagedFile("/etc/x-ui/vpn-ui-firewall.env", firewallConfig, 0600); err != nil {
		return err
	}
	if err = restartUnit("vpn-ui-firewall.service"); err != nil {
		return err
	}
	return nil
}

func quotePPPSecretField(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		if r == '\\' || r == '"' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func restartUnit(units ...string) error {
	var last error
	for _, unit := range units {
		out, err := exec.Command("systemctl", "restart", unit).CombinedOutput()
		if err == nil { return nil }
		last = fmt.Errorf("重启 %s 失败: %s", unit, strings.TrimSpace(string(out)))
	}
	return last
}

func ensureInclude(path, line string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) { return err }
	if strings.Contains(string(data), line) { return nil }
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil { return err }
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil { return err }
	defer f.Close()
	if len(data) == 0 { _, err = f.WriteString("config setup\n    uniqueids=no\n") }
	if err == nil { _, err = f.WriteString("\n"+line+"\n") }
	return err
}

func writeManagedFile(path, content string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil { return err }
	if _, err := os.Stat(path); err == nil {
		backup := path + ".vpn-ui.bak"
		if _, backupErr := os.Stat(backup); os.IsNotExist(backupErr) {
			if copyErr := copyFile(path, backup); copyErr != nil { return copyErr }
		}
	} else if !os.IsNotExist(err) { return err }
	return os.WriteFile(path, []byte(content), mode)
}

func restoreManagedFile(path string) error {
	backup := path + ".vpn-ui.bak"
	if _, err := os.Stat(backup); err == nil {
		if err = copyFile(backup, path); err != nil { return err }
		return os.Remove(backup)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) { return err }
	return nil
}

func removeManagedBlock(path, begin, end string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) { return nil }
	if err != nil { return err }
	text := string(data)
	start := "# " + begin
	finish := "# " + end
	i := strings.Index(text, start)
	if i < 0 { return nil }
	j := strings.Index(text[i:], finish)
	if j < 0 {
		text = text[:i]
	} else {
		text = text[:i] + text[i+j+len(finish):]
	}
	return os.WriteFile(path, []byte(text), 0600)
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil { return err }
	return os.WriteFile(dst, data, 0600)
}

func replaceManagedBlock(path, begin, end, block string, mode os.FileMode) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) { return err }
	text := string(data)
	start := "# "+begin
	finish := "# "+end
	newBlock := start+"\n"+block+finish+"\n"
	if i := strings.Index(text, start); i >= 0 {
		if j := strings.Index(text[i:], finish); j >= 0 {
			text = text[:i] + newBlock + text[i+j+len(finish):]
		} else {
			text = text[:i] + newBlock
		}
	} else {
		if text != "" && !strings.HasSuffix(text, "\n") { text += "\n" }
		text += "\n"+newBlock
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil { return err }
	return os.WriteFile(path, []byte(text), mode)
}
