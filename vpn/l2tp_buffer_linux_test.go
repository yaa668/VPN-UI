package vpn

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestL2TPDrops(t *testing.T) {
	data := "sl local_address\n0: 00000000:06A5 00000000:0000 07 0:0 0:0 0 0 0 123 2 0 12\n1: 00000000:1194 00000000:0000 07 0:0 0:0 0 0 0 124 2 0 99"
	got := l2tpDrops(data, 1701)
	if len(got) != 1 || got[123] != 12 {
		t.Fatalf("wrong UDP sockets: %v", got)
	}
	if receiveRequest(2048, 1024) != 0 || receiveRequest(2097152, 2097152) != 0 ||
		receiveRequest(1024, 16384) != 16384 || receiveRequest(1024, 2097152) != 524288 {
		t.Fatal("unsafe buffer sizing")
	}
}

func TestReceiveBufferOnPrivateUDPSocket(t *testing.T) {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if err := unix.Bind(fd, &unix.SockaddrInet4{Addr: [4]byte{127,0,0,1}}); err != nil {
		t.Fatal(err)
	}
	addr, err := unix.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	port := addr.(*unix.SockaddrInet4).Port
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		t.Fatal(err)
	}
	if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF, 4096); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct{ inode uint64; port int }{{stat.Ino+1,port},{stat.Ino,port+1}} {
		if changed, err := raiseL2TPReceive(fd, bad.inode, bad.port, 65536); err != nil || changed {
			t.Fatal("modified unrelated socket")
		}
	}
	if changed, err := raiseL2TPReceive(fd, stat.Ino, port, 65536); err != nil || !changed {
		t.Fatalf("failed to increase private socket: %v", err)
	}
}
