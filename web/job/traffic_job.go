package job

import (
	"time"
	"x-ui/database"
	"x-ui/database/model"
	"x-ui/logger"
	"x-ui/vpn"
	"x-ui/web/service"
)

// A single scheduler owns both writers. The ten-second tick reads one small
// aggregate; an enabled quota retains ten-second accounting and enforcement.
type TrafficJob struct {
	manager *vpn.Manager
	xray service.XrayService
	check *CheckInboundJob
	last time.Time
}

func NewTrafficJob() *TrafficJob {
	return &TrafficJob{manager:vpn.NewManager(),check:NewCheckInboundJob()}
}

func due(now,last time.Time, limited bool) bool {
	return limited || last.IsZero() || now.Sub(last)>=30*time.Second-time.Millisecond*500
}

func (j *TrafficJob) Run() {
	var counts struct {
		Active int
		VpnCount int
		Limited int
	}
	err:=database.GetDB().Model(&model.Inbound{}).Where("enable = ?",true).
		Select("count(*) AS active, coalesce(sum(case when protocol IN (?,?) then 1 else 0 end),0) AS vpn_count, coalesce(max(case when total > 0 or expiry_time > 0 then 1 else 0 end),0) AS limited",model.L2TP,model.IKEv2).
		Scan(&counts).Error
	if err!=nil {
		logger.Warning("traffic schedule:",err)
		return
	}
	if counts.Active==0 { j.last=time.Time{}; return }
	now:=time.Now()
	if !due(now,j.last,counts.Limited!=0) { return }
	j.last=now
	if counts.Active>counts.VpnCount {
		if err:=j.xray.CollectTraffic(); err!=nil { logger.Warning("Xray traffic:",err) }
	}
	if counts.VpnCount>0 {
		if err:=j.manager.CollectInboundTraffic(); err!=nil { logger.Warning("VPN traffic:",err) }
	}
	j.check.Run()
}
