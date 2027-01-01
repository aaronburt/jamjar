package guard

import (
	"bufio"
	"context"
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

const (
	connectTimeout = 10 * time.Second
	helloTimeout   = 10 * time.Second
	signInHeader   = "Proxy-Authenticate"
	signInScheme   = `Basic realm="JamJar"`
	connected      = "HTTP/1.1 200 Connection Established\r\n\r\n"
)

var errNotPublic = errors.New("this address is not on the public internet")

type Refusal struct {
	Status int
	Words  string
}

func (r Refusal) Error() string {
	return r.Words
}

type Config struct {
	Allowed    func(netip.Addr) bool
	Refuse     func(r *http.Request) error
	MatchNames bool
	Connect    func(ctx context.Context, network, address string) (net.Conn, error)
	Logger     *slog.Logger
}

type guard struct {
	config  Config
	forward *httputil.ReverseProxy
}

func New(config Config) http.Handler {
	if config.Connect == nil {
		config.Connect = dialer(config.Allowed).DialContext
	}
	g := &guard{config: config}
	g.forward = &httputil.ReverseProxy{
		Rewrite:      func(*httputil.ProxyRequest) {},
		Transport:    &http.Transport{DialContext: config.Connect, DisableCompression: true},
		ErrorHandler: g.fail,
	}
	return g
}

func dialer(allowed func(netip.Addr) bool) *net.Dialer {
	return &net.Dialer{
		Timeout: connectTimeout,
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
}

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tunnel := r.Method == http.MethodConnect
	if !tunnel && (r.URL.Scheme != "http" || r.URL.Host == "") {
		http.Error(w, "This is a proxy for JamJar's own containers.", http.StatusBadRequest)
		return
	}
	if g.config.Refuse != nil {
		if err := g.config.Refuse(r); err != nil {
			g.fail(w, r, err)
			return
		}
	}
	if tunnel {
		g.tunnel(w, r)
		return
	}
	g.forward.ServeHTTP(w, r)
}

func (g *guard) fail(w http.ResponseWriter, r *http.Request, err error) {
	var refusal Refusal
	switch {
	case errors.As(err, &refusal):
		if refusal.Status == http.StatusProxyAuthRequired {
			w.Header().Set(signInHeader, signInScheme)
		}
		http.Error(w, refusal.Words, refusal.Status)
	case errors.Is(err, errNotPublic):
		g.config.Logger.WarnContext(r.Context(), "guard refused an address that is not public", "host", r.Host)
		http.Error(w, "JamJar could not open this address.", http.StatusForbidden)
	default:
		http.Error(w, "JamJar could not open this address.", http.StatusBadGateway)
	}
}

func (g *guard) tunnel(w http.ResponseWriter, r *http.Request) {
	target, err := g.config.Connect(r.Context(), "tcp", r.Host)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	defer func() { _ = target.Close() }()
	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		g.fail(w, r, err)
		return
	}
	defer func() { _ = client.Close() }()
	if _, err := io.WriteString(client, connected); err != nil {
		return
	}
	if g.config.MatchNames && !g.helloMatches(r, client, buffered.Reader, target) {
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
	go pass(client, target)
	<-ended
	<-ended
}

func (g *guard) helloMatches(r *http.Request, client net.Conn, from *bufio.Reader, target io.Writer) bool {
	if err := client.SetReadDeadline(time.Now().Add(helloTimeout)); err != nil {
		return false
	}
	name, hello := readHello(from)
	if wanted := HostName(r.Host); name == "" || name != wanted {
		g.config.Logger.WarnContext(r.Context(), "guard closed a connection that asked for another name", "asked", r.Host, "named", name)
		return false
	}
	if err := client.SetReadDeadline(time.Time{}); err != nil {
		return false
	}
	_, err := target.Write(hello)
	return err == nil
}
