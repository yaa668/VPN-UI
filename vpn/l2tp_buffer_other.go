//go:build !linux
// +build !linux

package vpn

import "errors"

func TuneL2TPBuffer() error { return errors.New("L2TP socket tuning requires Linux") }
