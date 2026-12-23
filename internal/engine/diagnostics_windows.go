package engine

import (
	"fmt"
	"net/netip"

	"appproxy/internal/windivert"
)

func isLAN(addr netip.Addr) bool { return addr.IsPrivate() || addr.IsLinkLocalUnicast() }

func existingExternal(selected map[uint32]bool) []windivert.TCPConnection {
	connections, err := windivert.TCPConnections()
	if err != nil {
		return nil
	}
	var result []windivert.TCPConnection
	for _, c := range connections {
		remote := c.Flow.Remote.Addr()
		local := c.Flow.Local.Addr()
		if selected[c.PID] && c.State == 5 && local.Is4() && remote.Is4() && !remote.IsLoopback() && remote != local && !isLAN(remote) {
			result = append(result, c)
		}
	}
	return result
}

func (s *Session) PendingReconnects() int {
	s.reconnectMu.Lock()
	defer s.reconnectMu.Unlock()
	return len(s.existing)
}

// ReconnectExisting drops only external TCP connections present before this
// session started. The application can then establish fresh, proxied sockets.
func (s *Session) ReconnectExisting() (closed, failed int) {
	s.reconnectMu.Lock()
	defer s.reconnectMu.Unlock()
	select {
	case <-s.done:
		return 0, 0
	default:
	}
	current, err := windivert.TCPConnections()
	if err != nil {
		s.engine.report("读取现存连接失败：%v", err)
		return 0, len(s.existing)
	}
	owners := make(map[windivert.Flow]uint32)
	for _, c := range current {
		if c.State == 5 {
			owners[c.Flow] = c.PID
		}
	}
	for _, c := range s.existing {
		if owners[c.Flow] != c.PID || !s.engine.matcher.Matches(c.PID) || s.engine.routes.find(c.Flow, false, 0) != nil || windivert.OwnerPID(c.Flow) != c.PID {
			continue
		}
		if err := windivert.CloseTCP(c.Flow); err != nil {
			failed++
			s.engine.report("重连请求失败 · PID %d → %s：%v", c.PID, c.Flow.Remote, err)
			continue
		}
		closed++
		s.engine.report("已关闭旧外部连接 · PID %d → %s，等待应用自动重连", c.PID, c.Flow.Remote)
	}
	s.existing = nil
	return closed, failed
}

func reportExisting(selected map[uint32]bool, bypassLAN bool, log func(string)) {
	log(fmt.Sprintf("已识别 %d 个目标进程（含子孙进程）", len(selected)))
	connections, err := windivert.TCPConnections()
	if err != nil {
		log("读取现存 TCP 连接失败：" + err.Error())
		return
	}
	var local, lan, external, ipv6 int
	var details []string
	for _, c := range connections {
		if !selected[c.PID] || c.State != 5 {
			continue
		}
		remote := c.Flow.Remote.Addr()
		switch {
		case remote.IsLoopback() || remote == c.Flow.Local.Addr():
			local++
			continue
		case remote.Is6():
			ipv6++
		case isLAN(remote):
			lan++
		default:
			external++
		}
		if len(details) < 8 {
			details = append(details, fmt.Sprintf("现存连接 · PID %d → %s", c.PID, c.Flow.Remote))
		}
	}
	log(fmt.Sprintf("启动前已建立 TCP：本机 %d，局域网 %d，外部 IPv4 %d，IPv6 %d", local, lan, external, ipv6))
	for _, detail := range details {
		log(detail)
	}
	if external > 0 || (!bypassLAN && lan > 0) {
		log("已有连接会沿原路传输。请在代理启动后重新连接目标应用的外部网络。")
	}
	if lan > 0 && bypassLAN {
		log("局域网直连已启用，目标的内网连接会绕过代理。")
	}
	if ipv6 > 0 {
		log("当前内核只接管 IPv4 TCP，已有 IPv6 连接不会被代理。")
	}
	if local > 0 && external == 0 && ipv6 == 0 && (lan == 0 || bypassLAN) {
		log("当前目标没有可接管的外部 TCP 连接。本机回环连接始终直连。")
	}
}
