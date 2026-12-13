package controller

import (
	"net/http"
	"strconv"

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
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		jsonMsg(c, "获取 VPN 连接参数", errInvalidVPNUserID())
		return
	}
	credentials, err := a.manager.GetCredentials(uint(id))
	jsonObj(c, credentials, err)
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
