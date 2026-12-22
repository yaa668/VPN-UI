package service

import (
	"encoding/json"
	"errors"
	"sync"
	"time"
	"x-ui/logger"
	"x-ui/xray"

	"go.uber.org/atomic"
)

var p *xray.Process
var lock sync.Mutex
var isNeedXrayRestart atomic.Bool

type XrayService struct {
	inboundService InboundService
	settingService SettingService
}

func (s *XrayService) IsXrayRunning() bool {
	lock.Lock()
	defer lock.Unlock()
	return p != nil && p.IsRunning()
}

func (s *XrayService) GetXrayErr() error {
	lock.Lock()
	defer lock.Unlock()
	if p == nil { return nil }
	return p.GetErr()
}

func (s *XrayService) GetXrayResult() string {
	lock.Lock()
	defer lock.Unlock()
	if p == nil || p.IsRunning() { return "" }
	return p.GetResult()
}

func (s *XrayService) GetXrayVersion() string {
	lock.Lock()
	defer lock.Unlock()
	if p == nil { return "Unknown" }
	return p.GetVersion()
}

func (s *XrayService) GetXrayConfig() (*xray.Config, error) {
	templateConfig, err := s.settingService.GetXrayConfigTemplate()
	if err != nil {
		return nil, err
	}

	xrayConfig := &xray.Config{}
	err = json.Unmarshal([]byte(templateConfig), xrayConfig)
	if err != nil {
		return nil, err
	}
	inbounds, err := s.inboundService.GetAllInbounds()
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix() * 1000
	for _, inbound := range inbounds {
		if !inbound.Enable || inbound.IsVPNProtocol() ||
			(inbound.ExpiryTime > 0 && inbound.ExpiryTime <= now) ||
			(inbound.Total > 0 && inbound.Up+inbound.Down >= inbound.Total) {
			continue
		}
		inboundConfig := inbound.GenXrayInboundConfig()
		xrayConfig.InboundConfigs = append(xrayConfig.InboundConfigs, *inboundConfig)
	}
	return xrayConfig, nil
}

// Reset only inbound counters. Keep one pending batch if SQLite was busy,
// and commit it before resetting further counters.
var pendingTraffic []*xray.Traffic

func (s *XrayService) CollectTraffic() error {
	lock.Lock()
	defer lock.Unlock()
	return s.collectLocked()
}

func (s *XrayService) collectLocked() error {
	if len(pendingTraffic)>0 {
		if err:=s.inboundService.AddTraffic(pendingTraffic); err!=nil { return err }
		pendingTraffic=nil
	}
	if p==nil || !p.IsRunning() { return nil }
	traffic, err:=p.GetTraffic(true)
	if err!=nil { return err }
	if err=s.inboundService.AddTraffic(traffic); err!=nil {
		pendingTraffic=traffic
		return err
	}
	return nil
}

func (s *XrayService) stopLocked() error {
	if err:=s.collectLocked(); err!=nil {
		logger.Warning("final Xray traffic sample:",err)
	}
	return p.Stop()
}

func (s *XrayService) RestartXray(isForce bool) error {
	lock.Lock()
	defer lock.Unlock()
	logger.Debug("restart xray, force:", isForce)

	xrayConfig, err := s.GetXrayConfig()
	if err != nil {
		return err
	}

	if p != nil && p.IsRunning() {
		if !isForce && p.GetConfig().Equals(xrayConfig) {
			logger.Debug("not need to restart xray")
			return nil
		}
		if err := s.stopLocked(); err != nil && p.IsRunning() { return err }
	}

	p = xray.NewProcess(xrayConfig)
	return p.Start()
}

func (s *XrayService) StopXray() error {
	lock.Lock()
	defer lock.Unlock()
	logger.Debug("stop xray")
	if p != nil && p.IsRunning() {
		return s.stopLocked()
	}
	return errors.New("xray is not running")
}

func (s *XrayService) SetToNeedRestart() {
	isNeedXrayRestart.Store(true)
}

func (s *XrayService) IsNeedRestartAndSetFalse() bool {
	return isNeedXrayRestart.CAS(true, false)
}
