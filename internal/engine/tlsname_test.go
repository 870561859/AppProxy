package engine

import (
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

func TestTLSNameFromRealClientHello(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	client.SetDeadline(time.Now().Add(2 * time.Second))
	server.SetDeadline(time.Now().Add(2 * time.Second))
	go func() {
		tls.Client(client, &tls.Config{ServerName: "chatgpt.com", MinVersion: tls.VersionTLS12}).Handshake()
	}()
	var header [5]byte
	if _, err := io.ReadFull(server, header[:]); err != nil {
		t.Fatal(err)
	}
	length := int(binary.BigEndian.Uint16(header[3:5]))
	hello := make([]byte, length)
	if _, err := io.ReadFull(server, hello); err != nil {
		t.Fatal(err)
	}
	packet := append(header[:], hello...)
	if _, done := tlsName(packet[:9]); done {
		t.Fatal("partial TLS record must wait for more data")
	}
	if host, done := tlsName(packet); !done || host != "chatgpt.com" {
		t.Fatalf("host=%q done=%v", host, done)
	}
	// Split the original handshake across two TLS records.
	first := append([]byte{22, 3, 1, 0, 10}, hello[:10]...)
	second := append([]byte{22, 3, 1, byte((length - 10) >> 8), byte(length - 10)}, hello[10:]...)
	if host, done := tlsName(first); done || host != "" {
		t.Fatal("incomplete handshake should wait")
	}
	if host, done := tlsName(append(first, second...)); !done || host != "chatgpt.com" {
		t.Fatalf("fragmented handshake host=%q done=%v", host, done)
	}
	if host, done := tlsName([]byte("SSH-2.0")); host != "" || !done {
		t.Fatal("non-TLS stream should preserve numeric destination")
	}
}
