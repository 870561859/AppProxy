package engine

import (
	"appproxy/internal/process"
	"appproxy/internal/socks5"
	"appproxy/internal/windivert"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
)

type engine struct {
	api                       *windivert.API
	matcher                   *process.Matcher
	routes                    *routes
	proxy, username, password string
	port                      uint16
	bypassLAN                 bool
	resolveTLSName            bool
	unknown                   atomic.Uint64
	connections               atomic.Uint64
	uploaded, downloaded      atomic.Uint64
	active                    atomic.Uint64
	matched, bypassed, failed atomic.Uint64
	named, streamErrors       atomic.Uint64
	logger                    func(string)
}

func (e *engine) socketLoop(handle uintptr) error {
	for {
		var addr windivert.Address
		if _, err := e.api.Receive(handle, nil, &addr); err != nil {
			return err
		}
		key, pid, valid := windivert.SocketFlow(&addr)
		if valid {
			event := uint8(addr.Flags >> 8)
			e.routes.rememberOwner(key, pid, binary.LittleEndian.Uint64(addr.Data[:8]), event == 7)
		}
	}
}

func (e *engine) processPacket(packet []byte, address *windivert.Address) (send, modified bool) {
	p, valid := parsePacket(packet)
	if !valid {
		return true, false
	}
	if address.Flags&windivert.OutboundFlag == 0 {
		// The reflected listener is internal to the engine. Reject unsolicited traffic.
		return p.key.Remote.Port() != e.port, false
	}
	if p.key.Local.Port() == e.port {
		entry := e.routes.reverse(p.key.Local.Addr(), p.key.Remote)
		if entry == nil {
			return false, false
		}
		p.reflect(entry.key.Remote, entry.key.Local)
		copy(address.Data[:8], entry.iface[:])
		address.Flags &^= windivert.OutboundFlag
		return true, true
	}
	entry := e.routes.find(p.key, p.initialSYN(), p.seq)
	if entry == nil && p.initialSYN() {
		if e.routes.isDirect(p.key, p.seq) {
			return true, false
		}
		pid := e.routes.owner(p.key)
		if pid == 0 {
			pid = windivert.OwnerPID(p.key)
		}
		if pid == 0 {
			e.unknown.Add(1)
		}
		if !e.matcher.Matches(pid) {
			e.routes.rememberDirect(p.key, p.seq)
			return true, false
		}
		if e.bypassLAN && isLAN(p.key.Remote.Addr()) {
			if e.bypassed.Add(1) <= 12 {
				e.report("局域网直连 · PID %d → %s", pid, p.key.Remote)
			}
			e.routes.rememberDirect(p.key, p.seq)
			return true, false
		}
		if e.matched.Add(1) <= 12 {
			e.report("命中代理规则 · PID %d → %s", pid, p.key.Remote)
		}
		entry = e.routes.add(p.key, pid, p.seq, [8]byte(address.Data[:8]))
		if entry == nil {
			e.failed.Add(1)
			e.report("redirect capacity exhausted")
			return false, false
		}
	}
	if entry == nil {
		return true, false
	}
	if p.initialSYN() && p.seq != entry.seq {
		return false, false
	}
	p.reflect(netip.AddrPortFrom(entry.key.Remote.Addr(), entry.port), netip.AddrPortFrom(entry.key.Local.Addr(), e.port))
	address.Flags &^= windivert.OutboundFlag
	return true, true
}

func (e *engine) networkLoop(handle uintptr) error {
	const batchSize = 32
	buffer := make([]byte, batchSize*65575)
	addresses := make([]windivert.Address, batchSize)
	for {
		n, count, err := e.api.ReceiveBatch(handle, buffer, addresses)
		if err != nil {
			return err
		}
		read, write, keep := 0, 0, 0
		for i := 0; i < count; i++ {
			if n-read < 20 {
				return fmt.Errorf("truncated packet batch")
			}
			length := int(binary.BigEndian.Uint16(buffer[read+2 : read+4]))
			if length < 20 || length > n-read {
				return fmt.Errorf("invalid packet batch length %d", length)
			}
			packet := buffer[read : read+length]
			address := &addresses[i]
			read += length
			send, modified := e.processPacket(packet, address)
			if !send {
				continue
			}
			if modified {
				if err := e.api.Checksum(packet, address); err != nil {
					return err
				}
			}
			copy(buffer[write:write+length], packet)
			addresses[keep] = *address
			write += length
			keep++
		}
		if read != n {
			return fmt.Errorf("packet batch has trailing data")
		}
		if err := e.api.InjectBatch(handle, buffer[:write], addresses[:keep]); err != nil {
			return fmt.Errorf("reinject packet batch: %w", err)
		}
	}
}

func (e *engine) acceptLoop(ctx context.Context, listener *net.TCPListener, wg *sync.WaitGroup) error {
	for {
		client, err := listener.AcceptTCP()
		if err != nil {
			return err
		}
		local := client.LocalAddr().(*net.TCPAddr).AddrPort()
		peer := client.RemoteAddr().(*net.TCPAddr).AddrPort()
		entry := e.routes.accept(local.Addr().Unmap(), netip.AddrPortFrom(peer.Addr().Unmap(), peer.Port()))
		if entry == nil {
			client.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer client.Close()
			defer e.routes.finish(entry)
			var prefix []byte
			var name string
			if e.resolveTLSName && entry.key.Remote.Port() == 443 && !isLAN(entry.key.Remote.Addr()) {
				prefix, name = clientHelloName(client)
				if name != "" && e.named.Add(1) <= 20 {
					e.report("TLS 域名识别 · PID %d → %s · %s", entry.pid, entry.key.Remote, name)
				}
			}
			upstream, err := socks5.DialNamed(ctx, e.proxy, entry.key.Remote, name, e.username, e.password)
			if err != nil {
				e.failed.Add(1)
				e.report("PID %d -> %s: %v", entry.pid, entry.key.Remote, err)
				return
			}
			defer upstream.Close()
			if len(prefix) > 0 {
				n, err := upstream.Write(prefix)
				e.uploaded.Add(uint64(n))
				if err != nil || n != len(prefix) {
					e.failed.Add(1)
					e.report("TLS 首包转发失败 · PID %d → %s：%v", entry.pid, entry.key.Remote, err)
					return
				}
			}
			if e.connections.Add(1) <= 12 {
				e.report("代理连接已建立 · PID %d → %s", entry.pid, entry.key.Remote)
			}
			e.active.Add(1)
			defer e.active.Add(^uint64(0))
			if err := socks5.Relay(ctx, client, upstream, &e.uploaded, &e.downloaded); err != nil {
				if e.streamErrors.Add(1) <= 20 {
					e.report("连接传输中断 · PID %d → %s：%v", entry.pid, entry.key.Remote, err)
				}
			}
		}()
	}
}

func (e *engine) report(format string, args ...any) {
	if e.logger != nil {
		e.logger(fmt.Sprintf(format, args...))
	}
}
