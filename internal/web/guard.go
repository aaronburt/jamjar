package web

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"syscall"
	"time"
)

const guardConnectTimeout = 10 * time.Second

var (
	errNotPublic = errors.New("this address is not on the public internet")

	publicIPv6 = netip.MustParsePrefix("2000::/3")
	notPublic  = prefixes(
		"0.0.0.0/8",
		"100.64.0.0/10",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"192.88.99.0/24",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"240.0.0.0/4",
		"2001::/23",
		"2001:db8::/32",
		"2002::/16",
		"3fff::/20",
	)
)

func prefixes(texts ...string) []netip.Prefix {
	parsed := make([]netip.Prefix, len(texts))
	for i, text := range texts {
		parsed[i] = netip.MustParsePrefix(text)
	}
	return parsed
}

func IsPublic(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.Zone() != "" {
		return false
	}
	if address.Is6() && !publicIPv6.Contains(address) {
		return false
	}
	for _, prefix := range notPublic {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

type guard struct {
	dialer  net.Dialer
	forward *httputil.ReverseProxy
	logger  *slog.Logger
}

func NewGuard(allowed func(netip.Addr) bool, logger *slog.Logger) http.Handler {
	g := &guard{logger: logger}
	g.dialer = net.Dialer{
		Timeout: guardConnectTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			target, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("read the address to connect to: %w", err)
			}
			if !allowed(target.Addr()) {
				return errNotPublic
			}
			return nil
		},
	}
	g.forward = &httputil.ReverseProxy{
		Rewrite:      func(*httputil.ProxyRequest) {},
		Transport:    &http.Transport{DialContext: g.dialer.DialContext, DisableCompression: true},
		ErrorHandler: g.refuse,
	}
	return g
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodConnect:
		g.tunnel(w, r)
	case r.URL.Scheme == "http" && r.URL.Host != "":
		g.forward.ServeHTTP(w, r)
	default:
		http.Error(w, "This is a proxy for JamJar's browser.", http.StatusBadRequest)
	}
}

func (g *guard) refuse(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusBadGateway
	if errors.Is(err, errNotPublic) {
		status = http.StatusForbidden
		g.logger.WarnContext(r.Context(), "guard refused an address that is not public", "host", r.URL.Host)
	}
	http.Error(w, "JamJar could not open this address.", status)
}

func (g *guard) tunnel(w http.ResponseWriter, r *http.Request) {
	target, err := g.dialer.DialContext(r.Context(), "tcp", r.Host)
	if err != nil {
		g.refuse(w, r, err)
		return
	}
	defer func() { _ = target.Close() }()
	browser, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		g.refuse(w, r, err)
		return
	}
	defer func() { _ = browser.Close() }()
	if _, err := io.WriteString(browser, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	ended := make(chan struct{}, 2)
	pass := func(to net.Conn, from io.Reader) {
		_, _ = io.Copy(to, from)
		if half, ok := to.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		}
		ended <- struct{}{}
	}
	go pass(target, buffered)
	go pass(browser, target)
	<-ended
	<-ended
}
