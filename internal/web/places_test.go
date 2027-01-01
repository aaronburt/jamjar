package web_test

import (
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/guard"
)

const (
	privateHost = "127.0.0.1"
	publicHost  = "127.0.0.2"
)

func quiet() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func startGuard(t *testing.T) string {
	t.Helper()
	proxy := httptest.NewServer(guard.New(guard.Config{
		Allowed: func(address netip.Addr) bool { return address != netip.MustParseAddr(privateHost) },
		Logger:  quiet(),
	}))
	t.Cleanup(proxy.Close)
	return proxy.URL
}

func startSite(t *testing.T, host string, secure bool, handler http.Handler) string {
	t.Helper()
	listener, err := net.Listen("tcp", host+":0")
	require.NoError(t, err)
	site := httptest.NewUnstartedServer(handler)
	require.NoError(t, site.Listener.Close())
	site.Listener = listener
	if secure {
		site.StartTLS()
	} else {
		site.Start()
	}
	t.Cleanup(site.Close)
	return site.URL
}
