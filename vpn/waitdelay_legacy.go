//go:build !go1.20
// +build !go1.20

package vpn

import "os/exec"

// Older Go toolchains still apply CommandContext to the direct child.
func setWaitDelay(cmd *exec.Cmd) {}
