package job

import (
	"testing"
	"time"
)

func TestScheduleAndBoundedRecovery(t *testing.T) {
	now:=time.Now()
	if due(now,now.Add(-20*time.Second),false) || !due(now,now.Add(-30*time.Second),false) || !due(now,now.Add(-10*time.Second),true) {
		t.Fatal("unexpected accounting interval")
	}
	j:=NewCheckXrayRunningJob()
	for i:=0;i<4;i++ {
		if j.retry(now,false)!=(i<3) {t.Fatal("unbounded retry")}
	}
	j.retry(now,true)
	j.retry(now.Add(3*time.Minute),true)
	if !j.retry(now.Add(4*time.Minute),false){ t.Fatal("recovery did not rearm") }
}
