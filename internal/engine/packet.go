package engine

import (
	"appproxy/internal/windivert"
	"encoding/binary"
	"net/netip"
)

type flow = windivert.Flow

type packetTCP struct {
	bytes  []byte
	offset int
	key    flow
	seq    uint32
	flags  byte
}

func parsePacket(packet []byte) (packetTCP, bool) {
	if len(packet) < 40 || packet[0]>>4 != 4 || packet[9] != 6 {
		return packetTCP{}, false
	}
	offset := int(packet[0]&15) * 4
	if offset < 20 || offset+20 > len(packet) || binary.BigEndian.Uint16(packet[6:8])&0x3fff != 0 {
		return packetTCP{}, false
	}
	l := int(binary.BigEndian.Uint16(packet[2:4]))
	if l != len(packet) {
		return packetTCP{}, false
	}
	tcp := packet[offset:]
	if int(tcp[12]>>4)*4 < 20 || int(tcp[12]>>4)*4 > len(tcp) {
		return packetTCP{}, false
	}
	from := netip.AddrPortFrom(netip.AddrFrom4([4]byte(packet[12:16])), binary.BigEndian.Uint16(tcp[:2]))
	to := netip.AddrPortFrom(netip.AddrFrom4([4]byte(packet[16:20])), binary.BigEndian.Uint16(tcp[2:4]))
	return packetTCP{packet, offset, flow{Local: from, Remote: to}, binary.BigEndian.Uint32(tcp[4:8]), tcp[13]}, true
}

func (p packetTCP) initialSYN() bool { return p.flags&0x12 == 0x02 }

// Reflect a TCP segment into the local stack, preserving sequence/ack numbers.
func (p packetTCP) reflect(source, destination netip.AddrPort) {
	from, to := source.Addr().As4(), destination.Addr().As4()
	copy(p.bytes[12:16], from[:])
	copy(p.bytes[16:20], to[:])
	binary.BigEndian.PutUint16(p.bytes[p.offset:p.offset+2], source.Port())
	binary.BigEndian.PutUint16(p.bytes[p.offset+2:p.offset+4], destination.Port())
}
