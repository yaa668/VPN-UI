//go:build linux
// +build linux

package sys

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Count entries without parsing or retaining peer addresses. Linux procfs
// emits one header and newline-terminated rows, even on short reads.
func countSockets(reader io.Reader) (int, error) {
	var buf [16384]byte
	rows := 0
	var end byte
	for {
		n, err := reader.Read(buf[:])
		if n > 0 {
			rows += bytes.Count(buf[:n], []byte{'\n'})
			end = buf[n-1]
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	if end != 0 && end != '\n' {
		rows++
	}
	if rows > 0 {
		rows--
	}
	return rows, nil
}

func countFamily(root, proto string) (int, error) {
	total := 0
	for _, name := range []string{proto, proto+"6"} {
		f, err := os.Open(filepath.Join(root, "net", name))
		if os.IsNotExist(err) && name != proto {
			continue
		}
		if err != nil {
			return 0, err
		}
		n, err := countSockets(f)
		f.Close()
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func GetTCPCount() (int, error) { return countFamily(HostProc(), "tcp") }
func GetUDPCount() (int, error) { return countFamily(HostProc(), "udp") }

func defaultRoute(r io.Reader, v6 bool) string {
	var best string
	var metric uint64
	scan := bufio.NewScanner(r)
	for scan.Scan() {
		f := strings.Fields(scan.Text())
		var name, cost, flags string
		base := 10
		if v6 {
			if len(f)<10 || f[0]!=strings.Repeat("0",32) || f[1]!="00" {
				continue
			}
			name, cost, flags, base = f[9], f[5], f[8], 16
		} else {
			if len(f)<8 || f[1]!="00000000" || f[7]!="00000000" {
				continue
			}
			name, cost, flags = f[0], f[6], f[3]
		}
		mask, e := strconv.ParseUint(flags,16,64)
		value, err := strconv.ParseUint(cost,base,64)
		if e!=nil || err!=nil || mask&1==0 || mask&0x200!=0 || name=="lo" {
			continue
		}
		if best=="" || value<metric {
			best, metric = name, value
		}
	}
	return best
}

func DefaultInterface() string {
	for _, name := range []string{"route","ipv6_route"} {
		f, err := os.Open(filepath.Join(HostProc(),"net",name))
		if err != nil {
			continue
		}
		iface := defaultRoute(f,name=="ipv6_route")
		f.Close()
		if iface!="" {
			return iface
		}
	}
	return ""
}
