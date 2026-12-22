package vpn

import (
	"errors"
	"fmt"
	"os"
	"time"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Only consider IPv4 UDP sockets on the managed port. Use inode IDs, never
// print client addresses. /proc/net/udp fields 4 and 5 contain colon pairs.
func l2tpDrops(data string, port int) map[uint64]uint64 {
	drops := make(map[uint64]uint64)
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) < 13 || !strings.HasSuffix(f[1], fmt.Sprintf(":%04X", port)) {
			continue
		}
		inode, e1 := strconv.ParseUint(f[9], 10, 64)
		count, e2 := strconv.ParseUint(f[12], 10, 64)
		if e1 == nil && e2 == nil && inode != 0 {
			drops[inode] = count
		}
	}
	return drops
}

// Linux reports the doubled SO_RCVBUF value. Do not lower a larger setting
// or change the system-wide ceiling. Limit this experiment to one MiB.
func receiveRequest(current, limit int) int {
	if limit > 512*1024 {
		limit = 512 * 1024
	}
	if limit <= 0 || limit*2 <= current {
		return 0
	}
	return limit
}

func numberFile(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(raw)))
}

// TuneL2TPBuffer is an explicit, one-shot experiment for existing sockets.
// Require the systemd service's real executable and a matching socket inode
// with drops. No arbitrary PID/FD inputs, traffic reads or global settings.
func TuneL2TPBuffer() error {
	fw, err := os.ReadFile("/etc/x-ui/vpn-ui-firewall.env")
	if err != nil {
		return err
	}
	var port int
	for _, line := range strings.Split(string(fw), "\n") {
		if strings.HasPrefix(line, "L2TP_PORT=") {
			port, _ = strconv.Atoi(strings.TrimPrefix(line, "L2TP_PORT="))
		}
	}
	if port < 1 || port > 65535 || !strings.Contains("\n"+string(fw), "\nL2TP_ENABLED=true\n") {
		return errors.New("L2TP 未启用或端口无效")
	}
	raw, err := runCommand(5*time.Second, "systemctl", "show", "-p", "MainPID", "--value", "xl2tpd.service")
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		return errors.New("xl2tpd 没有可验证的 MainPID")
	}
	handle, _, errno := unix.Syscall(unix.SYS_PIDFD_OPEN, uintptr(pid), 0, 0)
	if errno != 0 {
		return fmt.Errorf("pidfd_open: %w", errno)
	}
	defer unix.Close(int(handle))
	base := fmt.Sprintf("/proc/%d/", pid)
	exe, err := os.Stat(base + "exe")
	wanted, checkErr := os.Stat("/usr/sbin/xl2tpd")
	if err != nil || checkErr != nil || !os.SameFile(exe, wanted) {
		return errors.New("无法确认 xl2tpd 服务身份")
	}
	limit, err := numberFile("/proc/sys/net/core/rmem_max")
	if err != nil {
		return err
	}
	udp, err := os.ReadFile("/proc/net/udp")
	if err != nil {
		return err
	}
	drops := l2tpDrops(string(udp), port)
	files, err := os.ReadDir(base + "fd")
	if err != nil {
		return err
	}
	changed := 0
	for _, file := range files {
		var inode uint64
		link, _ := os.Readlink(base + "fd/" + file.Name())
		if _, err := fmt.Sscanf(link, "socket:[%d]", &inode); err != nil || drops[inode] == 0 {
			continue
		}
		fd, err := strconv.Atoi(file.Name())
		if err != nil || fd < 0 {
			continue
		}
		copyFD, _, errno := unix.Syscall(unix.SYS_PIDFD_GETFD, handle, uintptr(fd), 0)
		if errno != 0 {
			return fmt.Errorf("pidfd_getfd: %w (保留系统权限限制)", errno)
		}
		ok, err := raiseL2TPReceive(int(copyFD), inode, port, limit)
		unix.Close(int(copyFD))
		if err != nil {
			return err
		}
		if ok {
			changed++
		}
	}
	fmt.Printf("已调整 %d 个有丢包记录的 xl2tpd UDP 套接字。仅在当前套接字生命周期内生效。\n", changed)
	return nil
}

func raiseL2TPReceive(fd int, inode uint64, port, limit int) (bool, error) {
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Ino != inode {
		return false, nil // A session closed and its descriptor was reused.
	}
	addr, err := unix.Getsockname(fd)
	local, ok := addr.(*unix.SockaddrInet4)
	if err != nil || !ok || local.Port != port {
		return false, nil
	}
	current, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF)
	if err != nil {
		return false, err
	}
	request := receiveRequest(current, limit)
	if request == 0 {
		return false, nil
	}
	if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF, request); err != nil {
		return false, err
	}
	actual, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF)
	if err != nil {
		return false, err
	}
	fmt.Printf("SO_RCVBUF %d -> %d bytes\n", current, actual)
	return actual > current, nil
}
