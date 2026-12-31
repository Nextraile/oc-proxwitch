package egress

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ProxyDialer dials arbitrary TCP targets through an HTTP proxy (CONNECT) or a
// SOCKS5 proxy.
type ProxyDialer struct {
	proxyURL *url.URL
	dialer   net.Dialer
}

// NewProxyDialer creates a dialer for an http:// or socks5:// proxy URL.
func NewProxyDialer(rawURL string) (*ProxyDialer, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" {
		return nil, fmt.Errorf("egress: invalid proxy url %q", rawURL)
	}
	switch parsed.Scheme {
	case "http", "socks5":
	default:
		return nil, fmt.Errorf("egress: unsupported proxy scheme %q", parsed.Scheme)
	}
	return &ProxyDialer{
		proxyURL: parsed,
		dialer:   net.Dialer{Timeout: 30 * time.Second},
	}, nil
}

// DialContext opens a connection to addr through the configured proxy.
func (d *ProxyDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, fmt.Errorf("egress: unsupported network %q", network)
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return nil, fmt.Errorf("egress: invalid target %q: %w", addr, err)
	}
	conn, err := d.dialer.DialContext(ctx, "tcp", d.proxyAddress())
	if err != nil {
		return nil, fmt.Errorf("egress: dial proxy %s: %w", d.proxyAddress(), err)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	var routed net.Conn
	switch d.proxyURL.Scheme {
	case "http":
		routed, err = d.httpConnect(conn, addr)
	case "socks5":
		routed, err = d.socks5Connect(conn, addr)
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return routed, nil
}

// Close releases resources held by the dialer. It is safe to call repeatedly.
func (d *ProxyDialer) Close() error {
	return nil
}

func (d *ProxyDialer) proxyAddress() string {
	if _, _, err := net.SplitHostPort(d.proxyURL.Host); err == nil {
		return d.proxyURL.Host
	}
	port := d.proxyURL.Port()
	if port == "" {
		if d.proxyURL.Scheme == "http" {
			port = "80"
		} else {
			port = "1080"
		}
	}
	return net.JoinHostPort(d.proxyURL.Hostname(), port)
}

func (d *ProxyDialer) httpConnect(conn net.Conn, addr string) (net.Conn, error) {
	var request strings.Builder
	fmt.Fprintf(&request, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", addr, addr)
	if d.proxyURL.User != nil {
		user := d.proxyURL.User.Username()
		password, _ := d.proxyURL.User.Password()
		token := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
		fmt.Fprintf(&request, "Proxy-Authorization: Basic %s\r\n", token)
	}
	request.WriteString("\r\n")
	if _, err := io.WriteString(conn, request.String()); err != nil {
		return nil, fmt.Errorf("egress: write proxy connect request: %w", err)
	}

	reader := bufio.NewReader(conn)
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("egress: read proxy connect response: %w", err)
	}
	fields := strings.Fields(statusLine)
	if len(fields) < 2 {
		return nil, fmt.Errorf("egress: invalid proxy connect response %q", strings.TrimSpace(statusLine))
	}
	status, err := strconv.Atoi(fields[1])
	if err != nil {
		return nil, fmt.Errorf("egress: invalid proxy connect status %q", fields[1])
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("egress: read proxy connect headers: %w", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	if status < 200 || status > 299 {
		return nil, fmt.Errorf("egress: proxy connect failed: %s", strings.TrimSpace(statusLine))
	}
	if reader.Buffered() > 0 {
		return &bufferedConn{Conn: conn, reader: reader}, nil
	}
	return conn, nil
}

func (d *ProxyDialer) socks5Connect(conn net.Conn, addr string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("egress: invalid target %q: %w", addr, err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("egress: invalid target port %q", portText)
	}

	methods := []byte{0x00}
	if d.proxyURL.User != nil {
		methods = []byte{0x00, 0x02}
	}
	greeting := append([]byte{0x05, byte(len(methods))}, methods...)
	if _, err := conn.Write(greeting); err != nil {
		return nil, fmt.Errorf("egress: write socks5 greeting: %w", err)
	}
	var choice [2]byte
	if _, err := io.ReadFull(conn, choice[:]); err != nil {
		return nil, fmt.Errorf("egress: read socks5 greeting: %w", err)
	}
	if choice[0] != 0x05 {
		return nil, fmt.Errorf("egress: unexpected socks5 version %d", choice[0])
	}
	switch choice[1] {
	case 0x00:
	case 0x02:
		if err := d.socks5Authenticate(conn); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("egress: socks5 proxy rejected authentication methods")
	}

	request := []byte{0x05, 0x01, 0x00}
	ip := net.ParseIP(host)
	switch {
	case ip != nil && ip.To4() != nil:
		request = append(request, 0x01)
		request = append(request, ip.To4()...)
	case ip != nil:
		request = append(request, 0x04)
		request = append(request, ip.To16()...)
	default:
		if len(host) > 255 {
			return nil, fmt.Errorf("egress: socks5 target host too long")
		}
		request = append(request, 0x03, byte(len(host)))
		request = append(request, host...)
	}
	var portBytes [2]byte
	binary.BigEndian.PutUint16(portBytes[:], uint16(port))
	request = append(request, portBytes[:]...)
	if _, err := conn.Write(request); err != nil {
		return nil, fmt.Errorf("egress: write socks5 connect request: %w", err)
	}

	var reply [4]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return nil, fmt.Errorf("egress: read socks5 connect reply: %w", err)
	}
	if reply[0] != 0x05 || reply[2] != 0x00 {
		return nil, fmt.Errorf("egress: invalid socks5 connect reply")
	}
	if reply[1] != 0x00 {
		return nil, fmt.Errorf("egress: socks5 connect failed with code %d", reply[1])
	}
	var trailing int
	switch reply[3] {
	case 0x01:
		trailing = 4 + 2
	case 0x04:
		trailing = 16 + 2
	case 0x03:
		var length [1]byte
		if _, err := io.ReadFull(conn, length[:]); err != nil {
			return nil, fmt.Errorf("egress: read socks5 bound address: %w", err)
		}
		trailing = int(length[0]) + 2
	default:
		return nil, fmt.Errorf("egress: invalid socks5 address type %d", reply[3])
	}
	if trailing > 0 {
		if _, err := io.CopyN(io.Discard, conn, int64(trailing)); err != nil {
			return nil, fmt.Errorf("egress: read socks5 bound address: %w", err)
		}
	}
	return conn, nil
}

func (d *ProxyDialer) socks5Authenticate(conn net.Conn) error {
	user := d.proxyURL.User.Username()
	password, _ := d.proxyURL.User.Password()
	if len(user) > 255 || len(password) > 255 {
		return fmt.Errorf("egress: socks5 credentials too long")
	}
	auth := []byte{0x01, byte(len(user))}
	auth = append(auth, user...)
	auth = append(auth, byte(len(password)))
	auth = append(auth, password...)
	if _, err := conn.Write(auth); err != nil {
		return fmt.Errorf("egress: write socks5 auth: %w", err)
	}
	var reply [2]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return fmt.Errorf("egress: read socks5 auth reply: %w", err)
	}
	if reply[0] != 0x01 || reply[1] != 0x00 {
		return fmt.Errorf("egress: socks5 authentication failed")
	}
	return nil
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}
