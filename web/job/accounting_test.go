package job

import (
	"path/filepath"
	"testing"
	"time"
	"x-ui/database"
	"x-ui/database/model"
	"x-ui/xray"
	"x-ui/web/service"
)

func TestAccountAndEnforce(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "test.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	row := model.Inbound{Enable: true, Tag: "inbound-8888", Port: 8888, Protocol: "shadowsocks", Total: 30}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	s := &service.InboundService{}
	if err := s.AddTraffic([]*xray.Traffic{
		{Tag: row.Tag, IsInbound: true, Up: 10, Down: 20},
		{Tag: row.Tag, Up: 999},
		{Tag: row.Tag, IsInbound: true},
	}); err != nil {
		t.Fatal(err)
	}
	job := NewTrafficJob()
	job.last = time.Now()
	job.Run()
	var got model.Inbound
	if err := db.First(&got, row.Id).Error; err != nil || got.Up != 10 || got.Down != 20 || got.Enable {
		t.Fatalf("incorrect quota accounting: %#v, error %v", got, err)
	}
	job.Run()
	if !job.last.IsZero() {
		t.Fatal("inactive schedule failed to idle")
	}
}
