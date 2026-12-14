package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"

	"x-ui/database"
	"x-ui/database/model"
	"x-ui/logger"
	"x-ui/vpn"
	"x-ui/web/global"
	"x-ui/web/service"
	"x-ui/web/session"
)

type InboundController struct {
	inboundService service.InboundService
	xrayService    service.XrayService
	vpnManager     *vpn.Manager
}

func NewInboundController(g *gin.RouterGroup) *InboundController {
	a := &InboundController{vpnManager: vpn.NewManager()}
	a.initRouter(g)
	a.startTask()
	return a
}

func (a *InboundController) initRouter(g *gin.RouterGroup) {
	g = g.Group("/inbound")

	g.POST("/list", a.getInbounds)
	g.POST("/add", a.addInbound)
	g.POST("/del/:id", a.delInbound)
	g.POST("/update/:id", a.updateInbound)
}

func (a *InboundController) startTask() {
	webServer := global.GetWebServer()
	c := webServer.GetCron()
	c.AddFunc("@every 10s", func() {
		if a.xrayService.IsNeedRestartAndSetFalse() {
			err := a.xrayService.RestartXray(false)
			if err != nil {
				logger.Error("restart xray failed:", err)
			}
		}
	})
}

func (a *InboundController) getInbounds(c *gin.Context) {
	user := session.GetLoginUser(c)
	inbounds, err := a.inboundService.GetInbounds(user.Id)
	if err != nil {
		jsonMsg(c, "获取", err)
		return
	}
	for _, inbound := range inbounds {
		if !inbound.IsVPNProtocol() {
			continue
		}
		var view vpn.L2TPInboundView
		var viewErr error
		if inbound.Protocol == model.L2TP {
			view, viewErr = a.vpnManager.GetL2TPInboundCredentials(inbound.Id)
		} else {
			view, viewErr = a.vpnManager.GetIKEv2InboundCredentials(inbound.Id)
		}
		if viewErr != nil {
			jsonMsg(c, "获取 VPN 入站账号", viewErr)
			return
		}
		settingsJSON, marshalErr := json.Marshal(view)
		if marshalErr != nil {
			jsonMsg(c, "读取 VPN 入站账号", marshalErr)
			return
		}
		inbound.Settings = string(settingsJSON)
	}
	jsonObj(c, inbounds, nil)
}

func (a *InboundController) validateVPNInbound(inbound *model.Inbound, ignoreID int) error {
	if !inbound.IsVPNProtocol() {
		return nil
	}
	if inbound.Port < 1 || inbound.Port > 65535 {
		return errors.New("入站端口必须在 1-65535 之间")
	}
	if inbound.Protocol == model.IKEv2 {
		if err := vpn.ValidateIKEv2InboundPort(inbound.Port); err != nil {
			return err
		}
	}
	if inbound.Protocol == model.L2TP && (inbound.Port == 500 || inbound.Port == 4500) {
		return errors.New("L2TP 数据端口不能占用 IPsec 握手端口 UDP 500 或 4500")
	}
	var count int64
	query := database.GetDB().Model(&model.Inbound{}).Where("protocol = ?", inbound.Protocol)
	if ignoreID > 0 {
		query = query.Where("id <> ?", ignoreID)
	}
	if err := query.Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%s 入站目前只支持创建一条，请编辑已有入站", inbound.Protocol)
	}
	if inbound.Settings == "" {
		inbound.Settings = "{}"
	}
	if inbound.StreamSettings == "" {
		inbound.StreamSettings = "{}"
	}
	if inbound.Sniffing == "" {
		inbound.Sniffing = "{}"
	}
	return nil
}

func (a *InboundController) applyVPNInbound() error {
	if err := a.vpnManager.UseInboundManagement(); err != nil {
		return err
	}
	return a.vpnManager.Apply()
}

func (a *InboundController) addInbound(c *gin.Context) {
	inbound := &model.Inbound{}
	if err := c.ShouldBind(inbound); err != nil {
		jsonMsg(c, "添加", err)
		return
	}
	user := session.GetLoginUser(c)
	inbound.UserId = user.Id
	var vpnCredentials vpn.L2TPInboundInput
	if inbound.IsVPNProtocol() {
		if inbound.Protocol == model.L2TP && inbound.Port == 0 {
			inbound.Port = 1701
		}
		if inbound.Protocol == model.IKEv2 && inbound.Port == 0 {
			inbound.Port = 500
		}
		if err := a.validateVPNInbound(inbound, 0); err != nil {
			jsonMsg(c, "添加 VPN 入站", err)
			return
		}
		if err := json.Unmarshal([]byte(inbound.Settings), &vpnCredentials); err != nil {
			jsonMsg(c, "读取 VPN 入站账号", err)
			return
		}
		var credentialErr error
		if inbound.Protocol == model.L2TP {
			credentialErr = a.vpnManager.ValidateL2TPInboundCredentials(0, vpnCredentials)
		} else {
			credentialErr = a.vpnManager.ValidateIKEv2InboundCredentials(0, vpnCredentials)
		}
		if credentialErr != nil {
			jsonMsg(c, "VPN 入站账号配置", credentialErr)
			return
		}
		inbound.Settings = "{}"
		inbound.Tag = fmt.Sprintf("vpnui-%s-%d", inbound.Protocol, inbound.Port)
	} else {
		inbound.Tag = fmt.Sprintf("inbound-%v", inbound.Port)
	}
	err := a.inboundService.AddInbound(inbound)
	if err != nil {
		jsonMsg(c, "添加", err)
		return
	}
	if inbound.IsVPNProtocol() {
		if inbound.Protocol == model.L2TP {
			err = a.vpnManager.SaveL2TPInboundCredentials(inbound.Id, vpnCredentials)
		} else {
			err = a.vpnManager.SaveIKEv2InboundCredentials(inbound.Id, vpnCredentials)
		}
		if err != nil {
			_ = a.inboundService.DelInbound(inbound.Id)
			jsonMsg(c, "入站已回滚，VPN 账号保存失败", err)
			return
		}
		if err = a.applyVPNInbound(); err != nil {
			jsonMsg(c, "入站已保存，但 VPN 服务应用失败", err)
			return
		}
	} else {
		a.xrayService.SetToNeedRestart()
	}
	jsonMsg(c, "添加", nil)
}

func (a *InboundController) delInbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "删除", err)
		return
	}
	oldInbound, err := a.inboundService.GetInbound(id)
	if err != nil {
		jsonMsg(c, "删除", err)
		return
	}
	if err = a.inboundService.DelInbound(id); err != nil {
		jsonMsg(c, "删除", err)
		return
	}
	if oldInbound.IsVPNProtocol() {
		if err = a.vpnManager.DeleteL2TPInboundCredentials(oldInbound.Id); err != nil {
			jsonMsg(c, "入站已删除，但 VPN 账号清理失败", err)
			return
		}
	}
	if oldInbound.IsVPNProtocol() {
		if err = a.applyVPNInbound(); err != nil {
			jsonMsg(c, "入站已删除，但 VPN 服务更新失败", err)
			return
		}
	} else {
		a.xrayService.SetToNeedRestart()
	}
	jsonMsg(c, "删除", nil)
}

func (a *InboundController) updateInbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "修改", err)
		return
	}
	oldInbound, err := a.inboundService.GetInbound(id)
	if err != nil {
		jsonMsg(c, "修改", err)
		return
	}
	inbound := &model.Inbound{Id: id}
	if err = c.ShouldBind(inbound); err != nil {
		jsonMsg(c, "修改", err)
		return
	}
	if inbound.Protocol == model.IKEv2 && inbound.Port == 0 {
		inbound.Port = 500
	}
	var vpnCredentials vpn.L2TPInboundInput
	if inbound.IsVPNProtocol() {
		if err = a.validateVPNInbound(inbound, id); err != nil {
			jsonMsg(c, "修改 VPN 入站", err)
			return
		}
		if err = json.Unmarshal([]byte(inbound.Settings), &vpnCredentials); err != nil {
			jsonMsg(c, "读取 VPN 入站账号", err)
			return
		}
		credentialID := id
		if oldInbound.Protocol != inbound.Protocol {
			credentialID = 0
		}
		if inbound.Protocol == model.L2TP {
			err = a.vpnManager.ValidateL2TPInboundCredentials(credentialID, vpnCredentials)
		} else {
			err = a.vpnManager.ValidateIKEv2InboundCredentials(credentialID, vpnCredentials)
		}
		if err != nil {
			jsonMsg(c, "VPN 入站账号配置", err)
			return
		}
		inbound.Settings = "{}"
	}
	if err = a.inboundService.UpdateInbound(inbound); err != nil {
		jsonMsg(c, "修改", err)
		return
	}

	oldWasVPN := oldInbound.IsVPNProtocol()
	newIsVPN := inbound.IsVPNProtocol()
	if oldWasVPN && (!newIsVPN || oldInbound.Protocol != inbound.Protocol) {
		if err = a.vpnManager.DeleteL2TPInboundCredentials(id); err != nil {
			jsonMsg(c, "入站已修改，但旧 VPN 账号清理失败", err)
			return
		}
	}
	if newIsVPN {
		if inbound.Protocol == model.L2TP {
			err = a.vpnManager.SaveL2TPInboundCredentials(id, vpnCredentials)
		} else {
			err = a.vpnManager.SaveIKEv2InboundCredentials(id, vpnCredentials)
		}
		if err != nil {
			jsonMsg(c, "入站已保存，但 VPN 账号保存失败", err)
			return
		}
	}
	if oldWasVPN || newIsVPN {
		if err = a.applyVPNInbound(); err != nil {
			jsonMsg(c, "入站已保存，但 VPN 服务应用失败", err)
			return
		}
	}
	if !oldWasVPN || !newIsVPN {
		a.xrayService.SetToNeedRestart()
	}
	jsonMsg(c, "修改", nil)
}
