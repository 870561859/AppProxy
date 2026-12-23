package engine

import (
	"appproxy/internal/socks5"
	"appproxy/internal/windivert"
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const integrationTarget = "198.51.100.42:443"

func TestNetworkChild(t *testing.T) {
	switch os.Getenv("APPPROXY_NETWORK_CHILD") {
	case "parent":
		if _, err := io.ReadAll(os.Stdin); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestNetworkChild$")
		cmd.Env = append(os.Environ(), "APPPROXY_NETWORK_CHILD=leaf")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child error: %v\n%s", err, output)
		}
	case "leaf":
		connection, err := net.DialTimeout("tcp4", integrationTarget, 6*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer connection.Close()
		connection.SetDeadline(time.Now().Add(6 * time.Second))
		payload := bytes.Repeat([]byte("app-proxy"), 8192)
		if _, err := connection.Write(payload); err != nil {
			t.Fatal(err)
		}
		reply := make([]byte, len(payload))
		if _, err := io.ReadFull(connection, reply); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(reply, payload) {
			t.Fatal("proxy echo mismatch")
		}
	case "actual-parent":
		if _, err := io.ReadAll(os.Stdin); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestNetworkChild$")
		cmd.Env = append(os.Environ(), "APPPROXY_NETWORK_CHILD=actual-leaf")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child error: %v\n%s", err, output)
		}
	case "actual-leaf":
		target := os.Getenv("APPPROXY_REAL_TARGET")
		if target == "" {
			target = "1.1.1.1:80"
		}
		host := os.Getenv("APPPROXY_REAL_HOST")
		if host == "" {
			host = "1.1.1.1"
		}
		if os.Getenv("APPPROXY_REAL_TLS") == "1" {
			dialer := net.Dialer{Timeout: 10 * time.Second}
			verifyHTTPS(t, host, func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "tcp4", target)
			})
			return
		}
		c, err := net.DialTimeout("tcp4", target, 8*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(8 * time.Second))
		if _, err := io.WriteString(c, "HEAD / HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		line, err := bufio.NewReader(c).ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "HTTP/1.") {
			t.Fatalf("HTTP response: %q %v", line, err)
		}
	}
}

func verifyHTTPS(t *testing.T, host string, dial func(context.Context, string, string) (net.Conn, error)) {
	t.Helper()
	transport := &http.Transport{DialContext: dial, TLSClientConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 2, TLSHandshakeTimeout: 10 * time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; i < 3; i++ {
		request, err := http.NewRequest(http.MethodHead, "https://"+host+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatalf("HTTPS request %d: %v", i+1, err)
		}
		response.Body.Close()
		t.Logf("HTTPS request %d: %s %d, TLS %x", i+1, response.Proto, response.StatusCode, response.TLS.Version)
	}
}

func TestDirectSOCKSTLS(t *testing.T) {
	proxy := os.Getenv("APPPROXY_REAL_PROXY")
	host := os.Getenv("APPPROXY_REAL_HOST")
	target := os.Getenv("APPPROXY_REAL_TARGET")
	if proxy == "" || host == "" || target == "" || os.Getenv("APPPROXY_REAL_TLS") != "1" {
		t.Skip("set real HTTPS test parameters")
	}
	destination, err := netip.ParseAddrPort(target)
	if err != nil {
		t.Fatal(err)
	}
	verifyHTTPS(t, host, func(ctx context.Context, _, _ string) (net.Conn, error) {
		if os.Getenv("APPPROXY_REAL_SNI") == "1" {
			return socks5.DialNamed(ctx, proxy, destination, host, "", "")
		}
		return socks5.Dial(ctx, proxy, destination, "", "")
	})
}

// Explicit real-proxy smoke test. Only the fixed public test destination and
// temporary listener are diverted; no application traffic or credentials are sent.
func TestActualSOCKSProxy(t *testing.T) {
	proxy := os.Getenv("APPPROXY_REAL_PROXY")
	if proxy == "" {
		t.Skip("set APPPROXY_REAL_PROXY to a locally available SOCKS5 endpoint")
	}
	target := os.Getenv("APPPROXY_REAL_TARGET")
	if target == "" {
		target = "1.1.1.1:80"
	}
	destination, err := netip.ParseAddrPort(target)
	if err != nil || !destination.Addr().Is4() {
		t.Fatal("APPPROXY_REAL_TARGET must be IPv4 host:port")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	root := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNetworkChild$")
	root.Env = append(os.Environ(), "APPPROXY_NETWORK_CHILD=actual-parent")
	ready, err := root.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	root.Stdout, root.Stderr = &output, &output
	if err := root.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if root.ProcessState == nil {
			root.Process.Kill()
			root.Wait()
		}
	}()
	session, err := start(ctx, Config{PIDs: []uint32{uint32(root.Process.Pid)}, Proxy: proxy, ResolveTLSName: os.Getenv("APPPROXY_REAL_SNI") == "1", DriverDir: "../../dist", Log: func(message string) { t.Log(message) }}, func(port uint16) string {
		return fmt.Sprintf("ip and tcp and !loopback and ((outbound and ((ip.DstAddr == %s and tcp.DstPort == %d) or tcp.SrcPort == %d)) or (inbound and tcp.DstPort == %d))", destination.Addr(), destination.Port(), port, port)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { session.Stop(); session.Wait() }()
	ready.Close()
	if err := root.Wait(); err != nil {
		t.Fatalf("target: %v\n%s\nstats: %+v", err, output.String(), session.Stats())
	}
	stats := session.Stats()
	if stats.Connections == 0 || stats.Uploaded == 0 || stats.Downloaded == 0 {
		t.Fatalf("HTTP request was not proxied: %+v", stats)
	}
	if os.Getenv("APPPROXY_REAL_SNI") == "1" && stats.Named == 0 {
		t.Fatalf("TLS hostname was not used: %+v", stats)
	}
	t.Logf("real proxy statistics: %+v", stats)
	session.Stop()
	if err := session.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestCloseControlledTCP(t *testing.T) {
	if os.Getenv("APPPROXY_DRIVER_TEST") != "1" {
		t.Skip("requires an elevated Windows test environment")
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialTCP("tcp4", nil, listener.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	key := windivert.Flow{Local: client.LocalAddr().(*net.TCPAddr).AddrPort(), Remote: client.RemoteAddr().(*net.TCPAddr).AddrPort()}
	key = windivert.Flow{Local: netip.AddrPortFrom(key.Local.Addr().Unmap(), key.Local.Port()), Remote: netip.AddrPortFrom(key.Remote.Addr().Unmap(), key.Remote.Port())}
	if windivert.OwnerPID(key) != uint32(os.Getpid()) {
		t.Fatal("test connection owner mismatch")
	}
	if err := windivert.CloseTCP(key); err != nil {
		t.Fatal(err)
	}
	client.SetReadDeadline(time.Now().Add(time.Second))
	var b [1]byte
	_, err = client.Read(b[:])
	if err == nil {
		t.Fatal("TCP connection still readable")
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("TCP connection was not reset")
	}
}

// This test loads the signed driver and only diverts the test address/listener.
// Run explicitly from an elevated terminal.
func TestDriverChildProxy(t *testing.T) {
	if os.Getenv("APPPROXY_DRIVER_TEST") != "1" {
		t.Skip("requires an elevated Windows test environment")
	}
	upstream, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	upstreamDone := make(chan error, 1)
	go func() {
		probe, err := upstream.Accept()
		if err != nil {
			upstreamDone <- err
			return
		}
		probe.SetDeadline(time.Now().Add(5 * time.Second))
		var probeGreeting [3]byte
		_, err = io.ReadFull(probe, probeGreeting[:])
		if err == nil && probeGreeting == [3]byte{5, 1, 0} {
			_, err = probe.Write([]byte{5, 0})
		} else if err == nil {
			err = fmt.Errorf("unexpected probe greeting")
		}
		probe.Close()
		if err != nil {
			upstreamDone <- err
			return
		}
		c, err := upstream.Accept()
		if err != nil {
			upstreamDone <- err
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(15 * time.Second))
		var greeting [3]byte
		if _, err := io.ReadFull(c, greeting[:]); err != nil {
			upstreamDone <- err
			return
		}
		if greeting != [3]byte{5, 1, 0} {
			upstreamDone <- fmt.Errorf("unexpected SOCKS greeting")
			return
		}
		if _, err := c.Write([]byte{5, 0}); err != nil {
			upstreamDone <- err
			return
		}
		var request [10]byte
		if _, err := io.ReadFull(c, request[:]); err != nil {
			upstreamDone <- err
			return
		}
		if request != [10]byte{5, 1, 0, 1, 198, 51, 100, 42, 1, 187} {
			upstreamDone <- fmt.Errorf("unexpected original destination %v", request)
			return
		}
		if _, err := c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80}); err != nil {
			upstreamDone <- err
			return
		}
		_, err = io.Copy(c, c)
		upstreamDone <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	root := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNetworkChild$")
	root.Env = append(os.Environ(), "APPPROXY_NETWORK_CHILD=parent")
	readyPipe, err := root.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	var rootOutput bytes.Buffer
	root.Stdout, root.Stderr = &rootOutput, &rootOutput
	if err := root.Start(); err != nil {
		t.Fatal(err)
	}
	waitStarted := false
	defer func() {
		root.Process.Kill()
		if !waitStarted {
			root.Wait()
		}
	}()
	session, err := start(ctx, Config{PIDs: []uint32{uint32(root.Process.Pid)}, Proxy: upstream.Addr().String(), ResolveTLSName: true, DriverDir: "../../dist"}, func(port uint16) string {
		return fmt.Sprintf("ip and tcp and !loopback and ((outbound and (ip.DstAddr == 198.51.100.42 or tcp.SrcPort == %d)) or (inbound and tcp.DstPort == %d))", port, port)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { session.Stop(); session.Wait() }()
	readyPipe.Close()
	rootDone := make(chan error, 1)
	waitStarted = true
	go func() { rootDone <- root.Wait() }()
	select {
	case err := <-rootDone:
		if err != nil {
			t.Fatalf("selected child: %v\n%s", err, rootOutput.String())
		}
	case <-session.Done():
		t.Fatalf("engine stopped: %v", session.Wait())
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stats := session.Stats()
	if stats.Connections != 1 || stats.Uploaded != 73728 || stats.Downloaded != 73728 {
		t.Fatalf("unexpected proxy stats: %+v", stats)
	}
	select {
	case err := <-upstreamDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	session.Stop()
	if err := session.Wait(); err != nil {
		t.Fatal(err)
	}
}
