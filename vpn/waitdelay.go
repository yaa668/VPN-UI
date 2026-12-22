//go:build go1.20
// +build go1.20

package vpn

import (
	"os/exec"
	"time"
)

func setWaitDelay(cmd *exec.Cmd) {
	cmd.WaitDelay = time.Second
}
