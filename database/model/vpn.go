package model

import "time"

// VPNUser stores credentials and policy for L2TP/IPsec and IKEv2/IPsec PSK.
// Ciphertext fields are never exposed through JSON APIs.
type VPNUser struct {
	ID             uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	Username       string    `json:"username" gorm:"size:64;uniqueIndex;not null"`
	Enabled        bool      `json:"enabled" gorm:"not null;default:true"`
	L2TPEnabled    bool      `json:"l2tpEnabled" gorm:"not null;default:false"`
	IKEv2Enabled   bool      `json:"ikev2Enabled" gorm:"not null;default:false"`
	PasswordCipher string    `json:"-" gorm:"type:text"`
	PSKCipher      string    `json:"-" gorm:"type:text"`
	ClientIP       string    `json:"clientIp"`
	ExpiryTime     int64     `json:"expiryTime" gorm:"not null;default:0"`
	TotalBytes     int64     `json:"totalBytes" gorm:"not null;default:0"`
	UploadBytes    int64     `json:"uploadBytes" gorm:"not null;default:0"`
	DownloadBytes  int64     `json:"downloadBytes" gorm:"not null;default:0"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// VPNSetting stores service-level settings separately from x-ui settings.
type VPNSetting struct {
	ID        uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	Key       string    `json:"key" gorm:"size:128;uniqueIndex;not null"`
	Value     string    `json:"-" gorm:"type:text"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// VPNConnection stores VPN client session snapshots.
type VPNConnection struct {
	ID             uint       `json:"id" gorm:"primaryKey;autoIncrement"`
	Username       string     `json:"username" gorm:"size:64;index"`
	Protocol       string     `json:"protocol" gorm:"size:16;index"`
	ClientIP       string     `json:"clientIp"`
	AssignedIP     string     `json:"assignedIp"`
	ConnectedAt    time.Time  `json:"connectedAt" gorm:"index"`
	DisconnectedAt *time.Time `json:"disconnectedAt"`
	UploadBytes    int64      `json:"uploadBytes" gorm:"not null;default:0"`
	DownloadBytes  int64      `json:"downloadBytes" gorm:"not null;default:0"`
}


// VPNInboundCredential stores credentials configured from the inbound editor.
// L2TP passwords and VPN PSKs are encrypted at rest; IKEv2 client identity is optional.
type VPNInboundCredential struct {
	InboundID       int       `json:"inboundId" gorm:"primaryKey;autoIncrement:false"`
	Username        string    `json:"-" gorm:"size:64;not null"`
	IKEv2Identifier string    `json:"-" gorm:"size:128;not null;default:''"`
	PasswordCipher  string    `json:"-" gorm:"type:text"`
	IPsecEnabled    bool      `json:"-" gorm:"not null;default:false"`
	PSKCipher       string    `json:"-" gorm:"type:text"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}
