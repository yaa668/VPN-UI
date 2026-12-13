package job

import (
	"x-ui/logger"
	"x-ui/web/service"
	"x-ui/vpn"
)

type CheckInboundJob struct {
	xrayService    service.XrayService
	inboundService service.InboundService
}

func NewCheckInboundJob() *CheckInboundJob {
	return new(CheckInboundJob)
}

func (j *CheckInboundJob) Run() {
	count, err := j.inboundService.DisableInvalidInbounds()
	if err != nil {
		logger.Warning("disable invalid inbounds err:", err)
	} else if count > 0 {
		logger.Debugf("disabled %v inbounds", count)
		j.xrayService.SetToNeedRestart()
		manager := vpn.NewManager()
		if manager.IsInboundManagementEnabled() {
			if applyErr := manager.Apply(); applyErr != nil {
				logger.Warning("apply VPN inbound expiry changes failed:", applyErr)
			}
		}
	}
}
