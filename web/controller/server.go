package controller

import (
	"github.com/gin-gonic/gin"
	"time"
	"sync"
	"x-ui/web/service"
)

type ServerController struct {
	BaseController

	serverService service.ServerService

	lastStatus        *service.Status
	statusMu sync.Mutex

	lastVersions        []string
	lastGetVersionsTime time.Time
}

func NewServerController(g *gin.RouterGroup) *ServerController {
	a := &ServerController{}
	a.initRouter(g)
	return a
}

func (a *ServerController) initRouter(g *gin.RouterGroup) {
	g = g.Group("/server")

	g.Use(a.checkLogin)
	g.POST("/status", a.status)
	g.POST("/getXrayVersion", a.getXrayVersion)
	g.POST("/installXray/:version", a.installXray)
}

// Only authenticated dashboard requests can initiate a refresh. Published
// snapshots are immutable, including while another request refreshes them.
func (a *ServerController) snapshot() *service.Status {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	if a.lastStatus == nil || time.Since(a.lastStatus.T) >= 5*time.Second {
		a.lastStatus = a.serverService.GetStatus(a.lastStatus)
	}
	return a.lastStatus
}

func (a *ServerController) status(c *gin.Context) {
	jsonObj(c, a.snapshot(), nil)
}

func (a *ServerController) getXrayVersion(c *gin.Context) {
	now := time.Now()
	if now.Sub(a.lastGetVersionsTime) <= time.Minute {
		jsonObj(c, a.lastVersions, nil)
		return
	}

	versions, err := a.serverService.GetXrayVersions()
	if err != nil {
		jsonMsg(c, "获取版本", err)
		return
	}

	a.lastVersions = versions
	a.lastGetVersionsTime = time.Now()

	jsonObj(c, versions, nil)
}

func (a *ServerController) installXray(c *gin.Context) {
	version := c.Param("version")
	err := a.serverService.UpdateXray(version)
	jsonMsg(c, "安装 xray", err)
}
