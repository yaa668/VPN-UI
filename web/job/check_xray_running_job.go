package job

import (
	"time"
	"x-ui/logger"
	"x-ui/web/service"
)

type CheckXrayRunningJob struct {
	xrayService service.XrayService
	retries int
	healthySince time.Time
}

func NewCheckXrayRunningJob() *CheckXrayRunningJob {
	return new(CheckXrayRunningJob)
}

func (j *CheckXrayRunningJob) retry(now time.Time,running bool) bool {
	if running {
		if j.healthySince.IsZero() { j.healthySince=now }
		if now.Sub(j.healthySince)>=2*time.Minute { j.retries=0 }
		return false
	}
	j.healthySince=time.Time{}
	if j.retries>=3 { return false }
	j.retries++
	return true
}

func (j *CheckXrayRunningJob) Run() {
	if j.retry(time.Now(),j.xrayService.IsXrayRunning()) {
		logger.Warning("Xray stopped unexpectedly, recovery attempt ",j.retries,"/3")
		j.xrayService.SetToNeedRestart()
	}
}
