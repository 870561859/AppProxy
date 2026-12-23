package windivert

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"path/filepath"
	"syscall"
	"unsafe"
)

// WinDivert 2.2's x64 address ABI (80 bytes).
type Address struct {
	Timestamp int64
	Flags     uint32
	Reserved  uint32
	Data      [64]byte
}

const OutboundFlag = 1 << 17

type API struct {
	dll                                                    *syscall.DLL
	open, recv, recvEx, sendEx, close, shutdown, checksums *syscall.Proc
}

func Load(dir string) (*API, error) {
	path, err := filepath.Abs(filepath.Join(dir, "WinDivert.dll"))
	if err != nil {
		return nil, err
	}
	dll, err := syscall.LoadDLL(path)
	if err != nil {
		return nil, fmt.Errorf("load WinDivert from %s: %w", path, err)
	}
	a := &API{dll: dll}
	for _, item := range []struct {
		name string
		dest **syscall.Proc
	}{
		{"WinDivertOpen", &a.open}, {"WinDivertRecv", &a.recv}, {"WinDivertRecvEx", &a.recvEx}, {"WinDivertSendEx", &a.sendEx},
		{"WinDivertClose", &a.close}, {"WinDivertShutdown", &a.shutdown}, {"WinDivertHelperCalcChecksums", &a.checksums},
	} {
		p, err := dll.FindProc(item.name)
		if err != nil {
			dll.Release()
			return nil, err
		}
		*item.dest = p
	}
	return a, nil
}

func (a *API) Close(handle uintptr)                 { a.close.Call(handle) }
func (a *API) Shutdown(handle uintptr, how uintptr) { a.shutdown.Call(handle, how) }
func (a *API) Unload()                              { a.dll.Release() }

func (a *API) Open(filter string, layer int, flags uintptr) (uintptr, error) {
	input, err := syscall.BytePtrFromString(filter)
	if err != nil {
		return 0, err
	}
	h, _, err := a.open.Call(uintptr(unsafe.Pointer(input)), uintptr(layer), 0, flags)
	if h == 0 || h == ^uintptr(0) {
		return 0, fmt.Errorf("WinDivertOpen (layer %d): %w", layer, err)
	}
	return h, nil
}

func (a *API) Receive(h uintptr, packet []byte, addr *Address) (int, error) {
	var ptr *byte
	if len(packet) > 0 {
		ptr = &packet[0]
	}
	var n uint32
	ok, _, err := a.recv.Call(h, uintptr(unsafe.Pointer(ptr)), uintptr(len(packet)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(addr)))
	if ok == 0 {
		return 0, err
	}
	return int(n), nil
}

func (a *API) Checksum(packet []byte, address *Address) error {
	ok, _, err := a.checksums.Call(uintptr(unsafe.Pointer(&packet[0])), uintptr(len(packet)), uintptr(unsafe.Pointer(address)), 0)
	if ok == 0 {
		return fmt.Errorf("checksum: %w", err)
	}
	return nil
}

func (a *API) ReceiveBatch(h uintptr, buffer []byte, addresses []Address) (int, int, error) {
	var n uint32
	addressBytes := uint32(len(addresses)) * uint32(unsafe.Sizeof(Address{}))
	ok, _, err := a.recvEx.Call(h, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), uintptr(unsafe.Pointer(&n)), 0, uintptr(unsafe.Pointer(&addresses[0])), uintptr(unsafe.Pointer(&addressBytes)), 0)
	if ok == 0 {
		return 0, 0, err
	}
	return int(n), int(addressBytes / uint32(unsafe.Sizeof(Address{}))), nil
}

func (a *API) InjectBatch(h uintptr, packets []byte, addresses []Address) error {
	if len(addresses) == 0 {
		return nil
	}
	var sent uint32
	ok, _, err := a.sendEx.Call(h, uintptr(unsafe.Pointer(&packets[0])), uintptr(len(packets)), uintptr(unsafe.Pointer(&sent)), 0, uintptr(unsafe.Pointer(&addresses[0])), uintptr(len(addresses))*unsafe.Sizeof(Address{}), 0)
	if ok == 0 {
		return err
	}
	if int(sent) != len(packets) {
		return fmt.Errorf("partial packet reinjection: %d/%d bytes", sent, len(packets))
	}
	return nil
}

type Flow struct{ Local, Remote netip.AddrPort }

func SocketFlow(a *Address) (Flow, uint32, bool) {
	d := a.Data[:]
	if d[56] != 6 {
		return Flow{}, 0, false
	}
	// The SOCKET layer supplies IPv4-mapped addresses as host-order 32-bit words.
	localIP := netip.AddrFrom4([4]byte{d[23], d[22], d[21], d[20]})
	remoteIP := netip.AddrFrom4([4]byte{d[39], d[38], d[37], d[36]})
	local := netip.AddrPortFrom(localIP, binary.LittleEndian.Uint16(d[52:54]))
	remote := netip.AddrPortFrom(remoteIP, binary.LittleEndian.Uint16(d[54:56]))
	return Flow{local, remote}, binary.LittleEndian.Uint32(d[16:20]), local.Port() != 0 && remote.Port() != 0
}

var tcpTable = syscall.NewLazyDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
var setTCPEntry = syscall.NewLazyDLL("iphlpapi.dll").NewProc("SetTcpEntry")

type TCPConnection struct {
	Flow  Flow
	PID   uint32
	State uint32
}

// CloseTCP removes one IPv4 TCP connection. The caller must verify its owner
// and obtain confirmation from the user before calling this operation.
func CloseTCP(key Flow) error {
	if !key.Local.Addr().Is4() || !key.Remote.Addr().Is4() {
		return fmt.Errorf("仅支持 IPv4 TCP")
	}
	var row [20]byte
	binary.LittleEndian.PutUint32(row[:4], 12) // MIB_TCP_STATE_DELETE_TCB
	local, remote := key.Local.Addr().As4(), key.Remote.Addr().As4()
	copy(row[4:8], local[:])
	binary.BigEndian.PutUint16(row[8:10], key.Local.Port())
	copy(row[12:16], remote[:])
	binary.BigEndian.PutUint16(row[16:18], key.Remote.Port())
	status, _, _ := setTCPEntry.Call(uintptr(unsafe.Pointer(&row[0])))
	if status != 0 {
		return syscall.Errno(status)
	}
	return nil
}

func tcpTableBuffer(family uintptr) ([]byte, error) {
	var size uint32
	status, _, _ := tcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, family, 5, 0)
	if status != 0 && status != 122 {
		return nil, syscall.Errno(status)
	}
	for attempts := 0; attempts < 3 && size >= 4; attempts++ {
		buffer := make([]byte, size)
		status, _, _ := tcpTable.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)), 0, family, 5, 0)
		if status == 122 {
			continue
		}
		if status != 0 {
			return nil, syscall.Errno(status)
		}
		return buffer, nil
	}
	return nil, fmt.Errorf("无法读取 TCP 连接表")
}

func TCPConnections() ([]TCPConnection, error) {
	var result []TCPConnection
	for _, family := range []uintptr{2, 23} {
		buffer, err := tcpTableBuffer(family)
		if err != nil {
			return nil, err
		}
		rows := int(binary.LittleEndian.Uint32(buffer[:4]))
		size := 24
		if family == 23 {
			size = 56
		}
		for i := 0; i < rows && 4+(i+1)*size <= len(buffer); i++ {
			r := buffer[4+i*size : 4+(i+1)*size]
			if family == 2 {
				local := netip.AddrPortFrom(netip.AddrFrom4([4]byte(r[4:8])), binary.BigEndian.Uint16(r[8:10]))
				remote := netip.AddrPortFrom(netip.AddrFrom4([4]byte(r[12:16])), binary.BigEndian.Uint16(r[16:18]))
				result = append(result, TCPConnection{Flow: Flow{Local: local, Remote: remote}, PID: binary.LittleEndian.Uint32(r[20:24]), State: binary.LittleEndian.Uint32(r[:4])})
			} else {
				local := netip.AddrPortFrom(netip.AddrFrom16([16]byte(r[:16])).Unmap(), binary.BigEndian.Uint16(r[20:22]))
				remote := netip.AddrPortFrom(netip.AddrFrom16([16]byte(r[24:40])).Unmap(), binary.BigEndian.Uint16(r[44:46]))
				result = append(result, TCPConnection{Flow: Flow{Local: local, Remote: remote}, PID: binary.LittleEndian.Uint32(r[52:56]), State: binary.LittleEndian.Uint32(r[48:52])})
			}
		}
	}
	return result, nil
}

// The IP Helper TCP owner table is a fallback when a SYN races a socket event.
func OwnerPID(key Flow) uint32 {
	buffer, err := tcpTableBuffer(2)
	if err == nil {
		rows := int(binary.LittleEndian.Uint32(buffer[:4]))
		for i := 0; i < rows && 4+(i+1)*24 <= len(buffer); i++ {
			r := buffer[4+i*24 : 4+(i+1)*24]
			local := netip.AddrPortFrom(netip.AddrFrom4([4]byte(r[4:8])), binary.BigEndian.Uint16(r[8:10]))
			remote := netip.AddrPortFrom(netip.AddrFrom4([4]byte(r[12:16])), binary.BigEndian.Uint16(r[16:18]))
			if key == (Flow{local, remote}) {
				return binary.LittleEndian.Uint32(r[20:24])
			}
		}
	}
	return 0
}
