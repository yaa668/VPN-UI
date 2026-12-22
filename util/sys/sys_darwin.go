// +build darwin

package sys

import (
	"github.com/shirou/gopsutil/net"
)

func GetTCPCount() (int, error) {
	stats, err := net.Connections("tcp")
	if err != nil {
		return 0, err
	}
	return len(stats), nil
}

func GetUDPCount() (int, error) {
	stats, err := net.Connections("udp")
	if err != nil {
		return 0, err
	}
	return len(stats), nil
}

func DefaultInterface() string {
	stats, _ := net.IOCounters(true)
	for _, nic := range stats {
		if nic.Name != "lo0" && nic.BytesSent > 0 {
			return nic.Name
		}
	}
	return ""
}
