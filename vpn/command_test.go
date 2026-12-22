package vpn

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBoundedProbe(t *testing.T) {
	start:=time.Now()
	_,err:=runCommand(50*time.Millisecond,"sleep","5")
	if !errors.Is(err,context.DeadlineExceeded) || time.Since(start)>2*time.Second {
		t.Fatalf("unbounded probe %v",err)
	}
}
