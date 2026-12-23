package socks5

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync/atomic"
	"time"
)

func authenticate(ctx context.Context, proxy, username, password string) (*net.TCPConn, error) {
	dialer := net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	connection, err := dialer.DialContext(ctx, "tcp", proxy)
	if err != nil {
		return nil, err
	}
	tcp := connection.(*net.TCPConn)
	keep := false
	defer func() {
		if !keep {
			tcp.Close()
		}
	}()
	deadline := time.Now().Add(10 * time.Second)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	tcp.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { tcp.Close() })
	defer stop()
	method := byte(0)
	if username != "" || password != "" {
		method = 2
	}
	if _, err := tcp.Write([]byte{5, 1, method}); err != nil {
		return nil, err
	}
	var negotiation [2]byte
	if _, err := io.ReadFull(tcp, negotiation[:]); err != nil {
		return nil, err
	}
	if negotiation != [2]byte{5, method} {
		return nil, fmt.Errorf("SOCKS5 authentication method rejected")
	}
	if method == 2 {
		if len(username) > 255 || len(password) > 255 || len(username) == 0 || len(password) == 0 {
			return nil, fmt.Errorf("invalid SOCKS5 credentials")
		}
		request := append([]byte{1, byte(len(username))}, username...)
		request = append(request, byte(len(password)))
		request = append(request, password...)
		if _, err := tcp.Write(request); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(tcp, negotiation[:]); err != nil {
			return nil, err
		}
		if negotiation != [2]byte{1, 0} {
			return nil, fmt.Errorf("SOCKS5 authentication failed")
		}
	}
	keep = true
	return tcp, nil
}

func Probe(ctx context.Context, proxy, username, password string) error {
	connection, err := authenticate(ctx, proxy, username, password)
	if err != nil {
		return err
	}
	return connection.Close()
}

func Dial(ctx context.Context, proxy string, destination netip.AddrPort, username, password string) (*net.TCPConn, error) {
	return DialNamed(ctx, proxy, destination, "", username, password)
}

// DialNamed uses a SOCKS5 domain address when a verified application hostname
// is available. The upstream proxy resolves the name instead of a local DNS IP.
func DialNamed(ctx context.Context, proxy string, destination netip.AddrPort, name, username, password string) (*net.TCPConn, error) {
	tcp, err := authenticate(ctx, proxy, username, password)
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			tcp.Close()
		}
	}()
	stop := context.AfterFunc(ctx, func() { tcp.Close() })
	defer stop()
	request := []byte{5, 1, 0}
	if name != "" {
		if len(name) > 255 {
			return nil, fmt.Errorf("SOCKS5 domain too long")
		}
		request = append(request, 3, byte(len(name)))
		request = append(request, name...)
	} else if destination.Addr().Is4() {
		address := destination.Addr().As4()
		request = append(request, 1)
		request = append(request, address[:]...)
	} else {
		address := destination.Addr().As16()
		request = append(request, 4)
		request = append(request, address[:]...)
	}
	request = binary.BigEndian.AppendUint16(request, destination.Port())
	if _, err := tcp.Write(request); err != nil {
		return nil, err
	}
	var reply [4]byte
	if _, err := io.ReadFull(tcp, reply[:]); err != nil {
		return nil, err
	}
	if reply[0] != 5 || reply[2] != 0 || reply[1] != 0 {
		return nil, fmt.Errorf("SOCKS5 CONNECT failed: status %d", reply[1])
	}
	var size int
	switch reply[3] {
	case 1:
		size = 4
	case 4:
		size = 16
	case 3:
		var length [1]byte
		if _, err := io.ReadFull(tcp, length[:]); err != nil {
			return nil, err
		}
		size = int(length[0])
	default:
		return nil, fmt.Errorf("unsupported SOCKS5 address type %d", reply[3])
	}
	var discard [257]byte
	if _, err := io.ReadFull(tcp, discard[:size+2]); err != nil {
		return nil, err
	}
	tcp.SetDeadline(time.Time{})
	keep = true
	return tcp, nil
}

type countingWriter struct {
	writer io.Writer
	count  *atomic.Uint64
}

func (w countingWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.count.Add(uint64(n))
	return n, err
}

func Relay(ctx context.Context, client, upstream *net.TCPConn, uploaded, downloaded *atomic.Uint64) error {
	stop := context.AfterFunc(ctx, func() { client.Close(); upstream.Close() })
	defer stop()
	type outcome struct {
		direction string
		err       error
	}
	done := make(chan outcome, 2)
	copyStream := func(dst, src *net.TCPConn, count *atomic.Uint64, direction string) {
		_, err := io.Copy(countingWriter{dst, count}, src)
		dst.CloseWrite()
		if err != nil {
			dst.Close()
			src.Close()
		}
		done <- outcome{direction, err}
	}
	go copyStream(upstream, client, uploaded, "上传")
	go copyStream(client, upstream, downloaded, "下载")
	first, second := <-done, <-done
	if ctx.Err() != nil {
		return nil
	}
	for _, result := range []outcome{first, second} {
		if result.err != nil && !errors.Is(result.err, net.ErrClosed) {
			return fmt.Errorf("%s转发：%w", result.direction, result.err)
		}
	}
	return nil
}
