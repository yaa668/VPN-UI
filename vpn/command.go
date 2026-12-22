package vpn

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

// No VPN probe may wait indefinitely for a child or an inherited output pipe.
func runCommand(limit time.Duration, name string, args ...string) ([]byte,error) {
	ctx,cancel:=context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd:=exec.CommandContext(ctx,name,args...)
	cmd.WaitDelay=time.Second
	out,err:=cmd.CombinedOutput()
	if ctx.Err()!=nil {
		return []byte(name+" timed out"),fmt.Errorf("%s: %w",name,ctx.Err())
	}
	return out,err
}

func runQuiet(limit time.Duration, name string, args ...string) error {
	_,err:=runCommand(limit,name,args...)
	return err
}
