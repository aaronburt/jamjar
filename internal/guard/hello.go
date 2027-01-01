package guard

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

var errHelloRead = errors.New("the name has been read")

func HostName(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	return SiteName(host)
}

func SiteName(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

type helloConn struct {
	net.Conn
	from io.Reader
}

func (c helloConn) Read(into []byte) (int, error)   { return c.from.Read(into) }
func (c helloConn) Write(piece []byte) (int, error) { return len(piece), nil }
func (c helloConn) SetDeadline(time.Time) error     { return nil }
func (c helloConn) Close() error                    { return nil }

func readHello(from io.Reader) (name string, read []byte) {
	var kept bytes.Buffer
	_ = tls.Server(helloConn{from: io.TeeReader(from, &kept)}, &tls.Config{
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			name = SiteName(hello.ServerName)
			return nil, errHelloRead
		},
	}).Handshake()
	return name, kept.Bytes()
}
