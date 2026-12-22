package controller

import (
	"testing"
	"time"
	"x-ui/web/service"
)

func TestDashboardConcurrentCache(t *testing.T) {
	snapshot := &service.Status{T: time.Now(), TcpCount: 19, UdpCount: 3}
	c := &ServerController{lastStatus: snapshot}
	results := make(chan *service.Status, 64)
	for i := 0; i < cap(results); i++ {
		go func() { results <- c.snapshot() }()
	}
	for i := 0; i < cap(results); i++ {
		if <-results != snapshot {
			t.Fatal("refreshed a fresh shared status")
		}
	}
}
