package xray

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultOnlineActivityWindow = 60 * time.Second

// OnlineUserTracker estimates currently active Xray accounts from per-user
// traffic deltas. Xray exposes cumulative user counters, not connection events.
type OnlineUserTracker struct {
	mu         sync.Mutex
	last       map[string]userTrafficCounters
	lastActive map[string]time.Time
}

type userTrafficCounters struct {
	up   int64
	down int64
}

func trafficChanged(current, previous int64) bool {
	if current < 0 {
		return false
	}
	if current >= previous {
		return current > previous
	}
	// Xray's existing traffic job periodically resets all counters.
	return current > 0
}

// Update records traffic activity and returns the number of accounts that
// transferred data within the activity window. It is safe to call concurrently.
func (t *OnlineUserTracker) Update(samples []*UserTraffic, now time.Time, window time.Duration) int {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.last == nil {
		t.last = make(map[string]userTrafficCounters)
	}
	if t.lastActive == nil {
		t.lastActive = make(map[string]time.Time)
	}
	if window <= 0 {
		window = defaultOnlineActivityWindow
	}

	for _, sample := range samples {
		if sample == nil || strings.TrimSpace(sample.Email) == "" {
			continue
		}
		email := strings.TrimSpace(sample.Email)
		current := userTrafficCounters{up: sample.Up, down: sample.Down}
		previous := t.last[email]
		if trafficChanged(current.up, previous.up) || trafficChanged(current.down, previous.down) {
			t.lastActive[email] = now
		}
		t.last[email] = current
	}

	for email, lastSeen := range t.lastActive {
		if now.Sub(lastSeen) > window {
			delete(t.lastActive, email)
		}
	}
	return len(t.lastActive)
}

// InboundEndpoint identifies an enabled Xray inbound listener.
type InboundEndpoint struct {
	Port     int
	Protocol string
}

func endpointPortAndHost(value string) (int, string, bool) {
	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		return 0, "", false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return 0, "", false
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return 0, "", false
	}
	return port, ip.String(), true
}

// parseEstablishedTCPClientIPs maps local inbound ports to distinct remote
// client IPs from established TCP sockets.
func parseEstablishedTCPClientIPs(output string, ports map[int]struct{}) map[int]map[string]struct{} {
	result := make(map[int]map[string]struct{})
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "ESTAB" {
			continue
		}
		localPort, _, ok := endpointPortAndHost(fields[3])
		if !ok {
			continue
		}
		if _, wanted := ports[localPort]; !wanted {
			continue
		}
		_, remoteIP, ok := endpointPortAndHost(fields[4])
		remoteAddress := net.ParseIP(remoteIP)
		if !ok || remoteAddress == nil || remoteAddress.IsLoopback() || remoteAddress.IsUnspecified() || remoteAddress.IsMulticast() {
			continue
		}
		if result[localPort] == nil {
			result[localPort] = make(map[string]struct{})
		}
		result[localPort][remoteIP] = struct{}{}
	}
	return result
}

// parseUDPConntrackClientIPs reads the original client-to-server tuple from
// Linux conntrack output. It intentionally counts unique remote IPs rather
// than UDP flows, because one device may create many UDP tuples.
func parseUDPConntrackClientIPs(output string, ports map[int]struct{}) map[int]map[string]struct{} {
	result := make(map[int]map[string]struct{})
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// /proc/net/nf_conntrack: "ipv4 2 udp 17 ..."
		// conntrack CLI: "udp 17 <timeout> ..."
		protocol := fields[0]
		if protocol == "ipv4" || protocol == "ipv6" {
			if len(fields) < 4 || !strings.HasPrefix(fields[2], "udp") {
				continue
			}
		} else if !strings.HasPrefix(protocol, "udp") {
			continue
		}
		var sourceIP string
		var destinationPort int
		for _, field := range fields {
			if strings.HasPrefix(field, "src=") && sourceIP == "" {
				sourceIP = strings.TrimPrefix(field, "src=")
			}
			if strings.HasPrefix(field, "dport=") && destinationPort == 0 {
				destinationPort, _ = strconv.Atoi(strings.TrimPrefix(field, "dport="))
			}
		}
		if sourceIP == "" || destinationPort < 1 {
			continue
		}
		if _, wanted := ports[destinationPort]; !wanted {
			continue
		}
		ip := net.ParseIP(sourceIP)
		if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
			continue
		}
		if result[destinationPort] == nil {
			result[destinationPort] = make(map[string]struct{})
		}
		result[destinationPort][ip.String()] = struct{}{}
	}
	return result
}

func mergeClientIPMaps(target, source map[int]map[string]struct{}) {
	for port, ips := range source {
		if target[port] == nil {
			target[port] = make(map[string]struct{})
		}
		for ip := range ips {
			target[port][ip] = struct{}{}
		}
	}
}

func removeLocalInterfaceIPs(byPort map[int]map[string]struct{}) {
	localIPs := make(map[string]struct{})
	addresses, err := net.InterfaceAddrs()
	if err == nil {
		for _, address := range addresses {
			ipText := strings.Split(address.String(), "/")[0]
			if ip := net.ParseIP(ipText); ip != nil {
				localIPs[ip.String()] = struct{}{}
			}
		}
	}
	for port, ips := range byPort {
		for ip := range ips {
			if _, isLocal := localIPs[ip]; isLocal {
				delete(ips, ip)
			}
		}
		if len(ips) == 0 {
			delete(byPort, port)
		}
	}
}

// GetActiveClientIPs returns active remote IPs grouped by the Xray inbound
// port. TCP is read from ss; UDP is read from conntrack when available.
func GetActiveClientIPs(endpoints []InboundEndpoint) map[int]map[string]struct{} {
	ports := make(map[int]struct{})
	for _, endpoint := range endpoints {
		if endpoint.Port > 0 && endpoint.Port <= 65535 {
			ports[endpoint.Port] = struct{}{}
		}
	}
	if len(ports) == 0 {
		return map[int]map[string]struct{}{}
	}

	result := make(map[int]map[string]struct{})
	ssContext, cancelSS := context.WithTimeout(context.Background(), time.Second)
	if output, err := exec.CommandContext(ssContext, "ss", "-Htn", "state", "established").CombinedOutput(); err == nil {
		mergeClientIPMaps(result, parseEstablishedTCPClientIPs(string(output), ports))
	}
	cancelSS()

	if _, err := exec.LookPath("conntrack"); err == nil {
		conntrackContext, cancelConntrack := context.WithTimeout(context.Background(), 2*time.Second)
		if output, err := exec.CommandContext(conntrackContext, "conntrack", "-L", "-p", "udp").CombinedOutput(); err == nil && len(output) > 0 {
			mergeClientIPMaps(result, parseUDPConntrackClientIPs(string(output), ports))
		}
		cancelConntrack()
	}
	// Read procfs as a fallback and as a second source when conntrack CLI
	// exists but is restricted by container permissions.
	for _, path := range []string{"/proc/net/nf_conntrack", "/proc/net/ip_conntrack"} {
		if data, err := os.ReadFile(path); err == nil {
			mergeClientIPMaps(result, parseUDPConntrackClientIPs(string(data), ports))
			break
		}
	}
	removeLocalInterfaceIPs(result)
	return result
}

// CountDistinctClientIPs counts remote IPs across all configured inbound ports.
// It is an estimate of connected devices, not a hardware/device identifier.
func CountDistinctClientIPs(byPort map[int]map[string]struct{}) int {
	unique := make(map[string]struct{})
	for _, ips := range byPort {
		for ip := range ips {
			unique[ip] = struct{}{}
		}
	}
	return len(unique)
}

// CountDistinctClientIPsForProtocols counts distinct remote IPs for protocols
// that do not expose per-user Xray statistics (for example SOCKS/HTTP/Dokodemo).
func CountDistinctClientIPsForProtocols(endpoints []InboundEndpoint, byPort map[int]map[string]struct{}, protocols map[string]bool) int {
	unique := make(map[string]struct{})
	for _, endpoint := range endpoints {
		if !protocols[strings.ToLower(endpoint.Protocol)] {
			continue
		}
		for ip := range byPort[endpoint.Port] {
			unique[ip] = struct{}{}
		}
	}
	return len(unique)
}
