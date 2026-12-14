package job

import (
	"x-ui/logger"
	"x-ui/vpn"
)

type VPNTrafficJob struct {
	manager *vpn.Manager
}

func NewVPNTrafficJob() *VPNTrafficJob {
	return &VPNTrafficJob{manager: vpn.NewManager()}
}

func (j *VPNTrafficJob) Run() {
	if err := j.manager.CollectInboundTraffic(); err != nil {
		logger.Warning("collect VPN inbound traffic failed:", err)
	}
}
