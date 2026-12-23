package engine

import (
	"encoding/binary"
	"net"
	"net/netip"
	"strings"
	"time"
)

const maxClientHello = 65536

// clientHelloName reads only the unencrypted TLS handshake metadata. It never
// decrypts the stream, and the original bytes are relayed without modification.
func clientHelloName(conn *net.TCPConn) (prefix []byte, name string) {
	conn.SetReadDeadline(time.Now().Add(350 * time.Millisecond))
	defer conn.SetReadDeadline(time.Time{})
	buffer := make([]byte, 4096)
	for len(prefix) < maxClientHello {
		limit := min(len(buffer), maxClientHello-len(prefix))
		n, err := conn.Read(buffer[:limit])
		prefix = append(prefix, buffer[:n]...)
		if found, done := tlsName(prefix); done {
			return prefix, found
		}
		if err != nil || n == 0 {
			break
		}
	}
	return prefix, ""
}

// tlsName reports whether enough bytes have arrived to identify the ClientHello.
// A TLS handshake may span multiple records or multiple TCP reads.
func tlsName(data []byte) (string, bool) {
	if len(data) > 0 && data[0] != 22 {
		return "", true
	}
	var handshake []byte
	for offset := 0; offset < len(data); {
		if len(data)-offset < 5 {
			return "", false
		}
		if data[offset] != 22 || data[offset+1] != 3 {
			return "", true
		}
		length := int(binary.BigEndian.Uint16(data[offset+3 : offset+5]))
		if length == 0 || length > 18432 {
			return "", true
		}
		if len(data)-offset-5 < length {
			return "", false
		}
		handshake = append(handshake, data[offset+5:offset+5+length]...)
		offset += 5 + length
		if len(handshake) < 4 {
			continue
		}
		if handshake[0] != 1 {
			return "", true
		}
		size := int(handshake[1])<<16 | int(handshake[2])<<8 | int(handshake[3])
		if size > maxClientHello-4 {
			return "", true
		}
		if len(handshake) >= size+4 {
			return parseClientHello(handshake[4 : 4+size]), true
		}
	}
	return "", false
}

func parseClientHello(data []byte) string {
	if len(data) < 35 {
		return ""
	}
	position := 34
	if !skipVector(data, &position, 1) || !skipVector(data, &position, 2) || !skipVector(data, &position, 1) || len(data)-position < 2 {
		return ""
	}
	length := int(binary.BigEndian.Uint16(data[position : position+2]))
	position += 2
	if length != len(data)-position {
		return ""
	}
	var name string
	for position < len(data) {
		if len(data)-position < 4 {
			return ""
		}
		kind := binary.BigEndian.Uint16(data[position : position+2])
		length := int(binary.BigEndian.Uint16(data[position+2 : position+4]))
		position += 4
		if length > len(data)-position {
			return ""
		}
		if kind == 0 {
			name = parseServerName(data[position : position+length])
		}
		position += length
	}
	// ECH GREASE is widely deployed. A visible SNI is still the outer public
	// endpoint used for the connection; the encrypted inner hostname is untouched.
	return name
}

func skipVector(data []byte, position *int, width int) bool {
	if len(data)-*position < width {
		return false
	}
	length := int(data[*position])
	if width == 2 {
		length = int(binary.BigEndian.Uint16(data[*position : *position+2]))
	}
	*position += width
	if length > len(data)-*position {
		return false
	}
	*position += length
	return true
}

func parseServerName(data []byte) string {
	if len(data) < 2 || int(binary.BigEndian.Uint16(data[:2])) != len(data)-2 {
		return ""
	}
	data = data[2:]
	for len(data) >= 3 {
		kind := data[0]
		length := int(binary.BigEndian.Uint16(data[1:3]))
		data = data[3:]
		if length > len(data) {
			return ""
		}
		if kind == 0 {
			host := strings.ToLower(string(data[:length]))
			if validServerName(host) {
				return host
			}
			return ""
		}
		data = data[length:]
	}
	return ""
}

func validServerName(host string) bool {
	if len(host) == 0 || len(host) > 253 || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}
