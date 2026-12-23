package engine

import (
	"appproxy/internal/process"
	"appproxy/internal/socks5"
	"appproxy/internal/windivert"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestSOCKSConnect(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		var greeting [3]byte
		if _, err := io.ReadFull(conn, greeting[:]); err != nil {
			done <- err
			return
		}
		if greeting != [3]byte{5, 1, 0} {
			done <- fmt.Errorf("unexpected greeting %v", greeting)
			return
		}
		if _, err := conn.Write([]byte{5, 0}); err != nil {
			done <- err
			return
		}
		var request [10]byte
		if _, err := io.ReadFull(conn, request[:]); err != nil {
			done <- err
			return
		}
		if request != [10]byte{5, 1, 0, 1, 1, 2, 3, 4, 1, 187} {
			done <- fmt.Errorf("unexpected request %v", request)
			return
		}
		_, err = conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80})
		done <- err
	}()
	connection, err := socks5.Dial(context.Background(), listener.Addr().String(), netip.MustParseAddrPort("1.2.3.4:443"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	connection.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSocketABI(t *testing.T) {
	if unsafe.Sizeof(windivert.Address{}) != 80 {
		t.Fatal("incorrect WinDivert address size")
	}
	var address windivert.Address
	binary.LittleEndian.PutUint32(address.Data[16:20], 123)
	binary.LittleEndian.PutUint32(address.Data[20:24], 0xc0a80102)
	binary.LittleEndian.PutUint32(address.Data[36:40], 0x01020304)
	binary.LittleEndian.PutUint16(address.Data[52:54], 50000)
	binary.LittleEndian.PutUint16(address.Data[54:56], 443)
	address.Data[56] = 6
	key, pid, ok := windivert.SocketFlow(&address)
	if !ok || pid != 123 || key.Local.String() != "192.168.1.2:50000" || key.Remote.String() != "1.2.3.4:443" {
		t.Fatalf("unexpected flow %v PID %d", key, pid)
	}
}

func testPacket(key flow, seq uint32, flags byte) []byte {
	packet := make([]byte, 40)
	packet[0], packet[9], packet[32], packet[33] = 0x45, 6, 0x50, flags
	binary.BigEndian.PutUint16(packet[2:4], uint16(len(packet)))
	raw := packetTCP{bytes: packet, offset: 20}
	raw.reflect(key.Local, key.Remote)
	binary.BigEndian.PutUint32(packet[24:28], seq)
	return packet
}

func TestRedirectRoundTrip(t *testing.T) {
	e := &engine{routes: newRoutes(), port: 45000}
	key := flow{Local: netip.MustParseAddrPort("192.168.1.2:51000"), Remote: netip.MustParseAddrPort("1.2.3.4:443")}
	entry := e.routes.add(key, 200, 300, [8]byte{5})
	var address windivert.Address
	address.Flags = windivert.OutboundFlag
	packet := testPacket(key, 300, 2)
	if send, modified := e.processPacket(packet, &address); !send || !modified || address.Flags&windivert.OutboundFlag != 0 {
		t.Fatal("SYN was not reflected")
	}
	forward, ok := parsePacket(packet)
	if !ok || forward.key.Local != netip.AddrPortFrom(key.Remote.Addr(), entry.port) || forward.key.Remote != netip.AddrPortFrom(key.Local.Addr(), e.port) {
		t.Fatalf("bad redirect %v", forward.key)
	}
	address.Flags = windivert.OutboundFlag
	packet = testPacket(flow{Local: forward.key.Remote, Remote: forward.key.Local}, 400, 18)
	if send, modified := e.processPacket(packet, &address); !send || !modified || address.Flags&windivert.OutboundFlag != 0 {
		t.Fatal("SYN-ACK was not reflected")
	}
	reverse, ok := parsePacket(packet)
	if !ok || reverse.key != (flow{Local: key.Remote, Remote: key.Local}) || address.Data[0] != 5 {
		t.Fatalf("bad reverse mapping %v", reverse.key)
	}
	if e.routes.accept(key.Local.Addr(), forward.key.Local) != entry {
		t.Fatal("cannot identify accepted connection")
	}
	if e.routes.accept(key.Local.Addr(), forward.key.Local) != nil {
		t.Fatal("duplicate accept allowed")
	}
}

func TestProcessChildHelper(t *testing.T) {
	mode := os.Getenv("APPPROXY_TEST_CHILD")
	if mode == "" {
		return
	}
	if mode == "leaf" {
		time.Sleep(8 * time.Second)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestProcessChildHelper$")
	cmd.Env = append(os.Environ(), "APPPROXY_TEST_CHILD=leaf")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	fmt.Println(cmd.Process.Pid)
	cmd.Wait()
}

func TestChildProcessSelection(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestProcessChildHelper$")
	cmd.Env = append(os.Environ(), "APPPROXY_TEST_CHILD=parent")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	var line [32]byte
	n, err := stdout.Read(line[:])
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.ParseUint(strings.TrimSpace(string(line[:n])), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := os.FindProcess(int(child))
	if err != nil {
		t.Fatal(err)
	}
	defer leaf.Kill()
	matcher, err := process.NewMatcher(nil, []uint32{uint32(cmd.Process.Pid)})
	if err != nil {
		t.Fatal(err)
	}
	defer matcher.Close()
	if !matcher.Matches(uint32(child)) || !matcher.Matches(uint32(cmd.Process.Pid)) || matcher.Matches(uint32(os.Getpid())) {
		t.Fatal("process tree match failed")
	}
	lateMatcher, err := process.NewMatcher(nil, []uint32{uint32(cmd.Process.Pid)})
	if err != nil {
		t.Fatal(err)
	}
	defer lateMatcher.Close()
	cmd.Process.Kill()
	cmd.Wait()
	if !matcher.Matches(uint32(child)) {
		t.Fatal("live child lost inheritance after its parent exited")
	}
	if !lateMatcher.Matches(uint32(child)) {
		t.Fatal("child first observed after parent exit was missed")
	}
}
