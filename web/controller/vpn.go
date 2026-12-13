package controller

import (
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
	"bytes"

	"x-ui/vpn"

	"github.com/gin-gonic/gin"
)

type VPNController struct {
	BaseController
	manager *vpn.Manager
}

func NewVPNController(g *gin.RouterGroup) *VPNController {
	a := &VPNController{manager: vpn.NewManager()}
	a.initRouter(g)
	return a
}

func (a *VPNController) initRouter(g *gin.RouterGroup) {
	g.GET("/vpn", a.page)
	g.GET("/vpn/", a.page)
	api := g.Group("/vpn/api")
	api.POST("/status", a.status)
	api.POST("/settings/get", a.getSettings)
	api.POST("/settings/save", a.saveSettings)
	api.POST("/users/list", a.listUsers)
	api.POST("/users/credentials/:id", a.credentials)
	api.GET("/users/:id/mobileconfig", a.mobileConfig)
	api.POST("/users/save", a.saveUser)
	api.POST("/users/delete/:id", a.deleteUser)
	api.POST("/users/toggle/:id", a.toggleUser)
	api.POST("/apply", a.apply)
}

func (a *VPNController) page(c *gin.Context) {
	html(c, "vpn.html", "VPN 协议管理", nil)
}

func (a *VPNController) status(c *gin.Context) {
	jsonObj(c, a.manager.Status(), nil)
}

func (a *VPNController) getSettings(c *gin.Context) {
	settings, err := a.manager.GetSettings()
	jsonObj(c, settings, err)
}

func (a *VPNController) saveSettings(c *gin.Context) {
	var settings vpn.Settings
	if err := c.ShouldBind(&settings); err != nil {
		jsonMsg(c, "保存 VPN 设置", err)
		return
	}
	err := a.manager.SaveSettings(settings)
	jsonMsg(c, "保存 VPN 设置", err)
}

func (a *VPNController) listUsers(c *gin.Context) {
	users, err := a.manager.ListUsers()
	jsonObj(c, users, err)
}

func (a *VPNController) credentials(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		jsonMsg(c, "获取 VPN 连接参数", errInvalidVPNUserID())
		return
	}
	credentials, err := a.manager.GetCredentials(uint(id))
	jsonObj(c, credentials, err)
}

func (a *VPNController) mobileConfig(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		jsonMsg(c, "生成 iPhone 配置", errInvalidVPNUserID())
		return
	}
	credentials, err := a.manager.GetCredentials(uint(id))
	if err != nil {
		jsonMsg(c, "生成 iPhone 配置", err)
		return
	}
	if !credentials.IKEv2Enabled || credentials.IKEv2PSK == "" {
		jsonMsg(c, "生成 iPhone 配置", fmt.Errorf("该用户未启用 IKEv2 或未设置 PSK"))
		return
	}
	if credentials.ServerHost == "" {
		jsonMsg(c, "生成 iPhone 配置", fmt.Errorf("请先在 VPN 设置中填写服务器地址"))
		return
	}
	profileUUID, err := newProfileUUID()
	if err != nil { jsonMsg(c, "生成 iPhone 配置", err); return }
	vpnUUID, err := newProfileUUID()
	if err != nil { jsonMsg(c, "生成 iPhone 配置", err); return }

	escape := func(value string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(value))
		return b.String()
	}
	profile := fmt.Sprintf(
		"<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"+
			"<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n"+
			"<plist version=\"1.0\"><dict>\n"+
			"<key>PayloadContent</key><array><dict>\n"+
			"<key>PayloadType</key><string>com.apple.vpn.managed</string>\n"+
			"<key>PayloadVersion</key><integer>1</integer>\n"+
			"<key>PayloadIdentifier</key><string>com.vpnui.ikev2.%s</string>\n"+
			"<key>PayloadUUID</key><string>%s</string>\n"+
			"<key>UserDefinedName</key><string>VPN-UI IKEv2 - %s</string>\n"+
			"<key>VPNType</key><string>IKEv2</string>\n"+
			"<key>IKEv2</key><dict>\n"+
			"<key>RemoteAddress</key><string>%s</string>\n"+
			"<key>RemoteIdentifier</key><string>%s</string>\n"+
			"<key>LocalIdentifier</key><string>%s</string>\n"+
			"<key>AuthenticationMethod</key><string>SharedSecret</string>\n"+
			"<key>SharedSecret</key><string>%s</string>\n"+
			"<key>ExtendedAuthEnabled</key><integer>0</integer>\n"+
			"<key>DeadPeerDetectionRate</key><string>Medium</string>\n"+
			"<key>DisableMOBIKE</key><integer>0</integer>\n"+
			"<key>EnableCertificateRevocationCheck</key><integer>0</integer>\n"+
			"<key>EnablePFS</key><integer>1</integer>\n"+
			"<key>DisconnectOnIdle</key><integer>0</integer>\n"+
			"</dict></dict></array>\n"+
			"<key>PayloadType</key><string>Configuration</string>\n"+
			"<key>PayloadVersion</key><integer>1</integer>\n"+
			"<key>PayloadIdentifier</key><string>com.vpnui.profile.%s</string>\n"+
			"<key>PayloadUUID</key><string>%s</string>\n"+
			"<key>PayloadDisplayName</key><string>VPN-UI IKEv2</string>\n"+
			"<key>PayloadOrganization</key><string>VPN-UI</string>\n"+
			"<key>PayloadRemovalDisallowed</key><false/>\n"+
			"</dict></plist>\n",
		escape(credentials.Username), vpnUUID, escape(credentials.Username),
		escape(credentials.ServerHost), escape(credentials.ServerID),
		escape(credentials.LocalID), escape(credentials.IKEv2PSK),
		escape(credentials.Username), profileUUID,
	)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"vpn-ui-%s.mobileconfig\"", credentials.Username))
	c.Data(http.StatusOK, "application/x-apple-aspen-config", []byte(profile))
}

func newProfileUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil { return "", err }
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (a *VPNController) saveUser(c *gin.Context) {
	var input vpn.UserInput
	if err := c.ShouldBind(&input); err != nil {
		jsonMsg(c, "保存 VPN 用户", err)
		return
	}
	err := a.manager.SaveUser(input)
	jsonMsg(c, "保存 VPN 用户", err)
}

func (a *VPNController) deleteUser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		jsonMsg(c, "删除 VPN 用户", errInvalidVPNUserID())
		return
	}
	jsonMsg(c, "删除 VPN 用户", a.manager.DeleteUser(uint(id)))
}

func (a *VPNController) toggleUser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		jsonMsg(c, "修改 VPN 用户状态", errInvalidVPNUserID())
		return
	}
	var input struct {
		Enabled bool `json:"enabled" form:"enabled"`
	}
	if err := c.ShouldBind(&input); err != nil {
		jsonMsg(c, "修改 VPN 用户状态", err)
		return
	}
	jsonMsg(c, "修改 VPN 用户状态", a.manager.SetUserEnabled(uint(id), input.Enabled))
}

func (a *VPNController) apply(c *gin.Context) {
	err := a.manager.Apply()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "msg": err.Error()})
		return
	}
	jsonMsg(c, "应用 VPN 配置", nil)
}

func errInvalidVPNUserID() error {
	return strconv.ErrSyntax
}
