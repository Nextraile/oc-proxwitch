package egress

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
)

func startTestProxy(t *testing.T, handle func(net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go handle(conn)
		}
	}()
	return listener.Addr().String()
}

func TestProxyDialerHTTPConnectAndEcho(t *testing.T) {
	connectTarget := make(chan string, 1)
	addr := startTestProxy(t, func(conn net.Conn) {
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		connectTarget <- line
		for {
			header, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if header == "\r\n" {
				break
			}
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		payload := make([]byte, 4)
		if _, err := io.ReadFull(reader, payload); err != nil {
			return
		}
		_, _ = conn.Write(payload)
	})

	dialer, err := NewProxyDialer("http://" + addr)
	if err != nil {
		t.Fatalf("NewProxyDialer() error = %v", err)
	}
	conn, err := dialer.DialContext(context.Background(), "tcp", "example.test:443")
	if err != nil {
		t.Fatalf("DialContext() error = %v", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write through tunnel: %v", err)
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read through tunnel: %v", err)
	}
	if string(reply) != "ping" {
		t.Fatalf("tunnel echoed %q, want ping", reply)
	}
	if line := <-connectTarget; line != "CONNECT example.test:443 HTTP/1.1\r\n" {
		t.Fatalf("CONNECT request line = %q", line)
	}
}

func TestProxyDialerSOCKS5ConnectAndEcho(t *testing.T) {
	type target struct {
		host string
		port uint16
	}
	requested := make(chan target, 1)
	var requestedHost string
	var requestedPort uint16
	addr := startTestProxy(t, func(conn net.Conn) {
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		greeting := make([]byte, 3)
		if _, err := io.ReadFull(reader, greeting); err != nil {
			return
		}
		if greeting[0] != 0x05 || greeting[1] != 1 || greeting[2] != 0x00 {
			return
		}
		_, _ = conn.Write([]byte{0x05, 0x00})

		header := make([]byte, 4)
		if _, err := io.ReadFull(reader, header); err != nil {
			return
		}
		if header[3] == 0x03 {
			length, err := reader.ReadByte()
			if err != nil {
				return
			}
			host := make([]byte, length)
			if _, err := io.ReadFull(reader, host); err != nil {
				return
			}
			requestedHost = string(host)
		} else {
			requestedHost = "unexpected-type"
		}
		var port [2]byte
		if _, err := io.ReadFull(reader, port[:]); err != nil {
			return
		}
		requestedPort = binary.BigEndian.Uint16(port[:])
		requested <- target{host: requestedHost, port: requestedPort}
		// success, IPv4 0.0.0.0:0
		_, _ = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		payload := make([]byte, 4)
		if _, err := io.ReadFull(reader, payload); err != nil {
			return
		}
		_, _ = conn.Write(payload)
	})

	dialer, err := NewProxyDialer("socks5://" + addr)
	if err != nil {
		t.Fatalf("NewProxyDialer() error = %v", err)
	}
	conn, err := dialer.DialContext(context.Background(), "tcp", "example.test:443")
	if err != nil {
		t.Fatalf("DialContext() error = %v", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write through socks5: %v", err)
	}
	reply := make([]byte, 4)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read through socks5: %v", err)
	}
	if string(reply) != "ping" {
		t.Fatalf("socks5 echoed %q, want ping", reply)
	}
	if got := <-requested; got.host != "example.test" || got.port != 443 {
		t.Fatalf("socks5 target = %s:%d, want example.test:443", got.host, got.port)
	}
}

func TestProxyDialerRejectsInvalidConfiguration(t *testing.T) {
	for _, raw := range []string{"", "ftp://127.0.0.1:21", "http://", "://bad"} {
		if _, err := NewProxyDialer(raw); err == nil {
			t.Errorf("NewProxyDialer(%q) error = nil, want error", raw)
		}
	}
	dialer, err := NewProxyDialer("http://127.0.0.1:8080")
	if err != nil {
		t.Fatalf("NewProxyDialer() error = %v", err)
	}
	if _, err := dialer.DialContext(context.Background(), "udp", "example.test:53"); err == nil {
		t.Fatal("DialContext(udp) error = nil, want unsupported network error")
	}
	if _, err := dialer.DialContext(context.Background(), "tcp", "example.test"); err == nil {
		t.Fatal("DialContext(missing port) error = nil, want invalid target error")
	}
	if err := dialer.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
}

func TestProxyDialerPropagatesConnectFailure(t *testing.T) {
	addr := startTestProxy(t, func(conn net.Conn) {
		defer func() { _ = conn.Close() }()
		reader := bufio.NewReader(conn)
		_, _ = reader.ReadString('\n')
		for {
			header, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if header == "\r\n" {
				break
			}
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\n\r\n")
	})
	dialer, err := NewProxyDialer("http://" + addr)
	if err != nil {
		t.Fatalf("NewProxyDialer() error = %v", err)
	}
	_, err = dialer.DialContext(context.Background(), "tcp", "example.test:443")
	if err == nil {
		t.Fatal("DialContext() error = nil, want proxy connect failure")
	}
}
