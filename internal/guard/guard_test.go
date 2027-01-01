package guard_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/guard"
)

const (
	privateHost = "127.0.0.1"
	publicHost  = "127.0.0.2"
)

func TestOnlyPublicAddressesCount(t *testing.T) {
	for address, public := range map[string]bool{
		"1.1.1.1":              true,
		"93.184.215.14":        true,
		"2606:4700:4700::1111": true,
		"::ffff:1.1.1.1":       true,
		"127.0.0.1":            false,
		"10.0.0.1":             false,
		"172.28.0.2":           false,
		"192.168.1.1":          false,
		"169.254.169.254":      false,
		"100.64.0.1":           false,
		"0.0.0.0":              false,
		"0.1.2.3":              false,
		"198.18.0.1":           false,
		"224.0.0.1":            false,
		"255.255.255.255":      false,
		"::1":                  false,
		"::":                   false,
		"::ffff:192.168.1.1":   false,
		"::ffff:127.0.0.1":     false,
		"64:ff9b::192.168.1.1": false,
		"2002:c0a8:0101::1":    false,
		"2001:0:1234::1":       false,
		"fd00::1":              false,
		"fe80::1":              false,
		"fec0::1":              false,
		"ff02::1":              false,
	} {
		assert.Equal(t, public, guard.IsPublic(netip.MustParseAddr(address)), address)
	}
}

func allowAllButPrivateHost(address netip.Addr) bool {
	return address != netip.MustParseAddr(privateHost)
}

func quiet() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func startGuard(t *testing.T) string {
	t.Helper()
	return startGuardWith(t, guard.Config{Allowed: allowAllButPrivateHost, Logger: quiet()})
}

func startGuardWith(t *testing.T, config guard.Config) string {
	t.Helper()
	proxy := httptest.NewServer(guard.New(config))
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

func throughGuard(t *testing.T, proxy string) *http.Client {
	t.Helper()
	address, err := url.Parse(proxy)
	require.NoError(t, err)
	return &http.Client{Transport: &http.Transport{
		Proxy:           http.ProxyURL(address),
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
}

func TestGuardPassesPublicAddressesAndRefusesOthers(t *testing.T) {
	client := throughGuard(t, startGuard(t))
	for _, secure := range []bool{false, true} {
		reached := false
		open := startSite(t, publicHost, secure, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			_, _ = w.Write(append([]byte("got "), body...))
		}))
		closed := startSite(t, privateHost, secure, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))

		sent := bytes.Repeat([]byte("x"), 1<<20)
		response, err := client.Post(open, "text/plain", bytes.NewReader(sent))
		require.NoError(t, err)
		body, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		assert.Len(t, body, len(sent)+len("got "))

		response, err = client.Get(closed)
		if secure {
			assert.ErrorContains(t, err, "Forbidden")
		} else {
			require.NoError(t, err)
			assert.Equal(t, http.StatusForbidden, response.StatusCode)
			require.NoError(t, response.Body.Close())
		}
		assert.False(t, reached)
	}
}

func TestGuardChecksTheAddressANameLeadsTo(t *testing.T) {
	reached := false
	site := startSite(t, privateHost, false, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	parsed, err := url.Parse(site)
	require.NoError(t, err)

	response, err := throughGuard(t, startGuard(t)).Get("http://localhost:" + parsed.Port())
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	assert.NotEqual(t, http.StatusOK, response.StatusCode)
	assert.False(t, reached)
}

func TestGuardIsNotAWebsite(t *testing.T) {
	response, err := http.Get(startGuard(t) + "/")
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	assert.Equal(t, http.StatusBadRequest, response.StatusCode)
}

func TestGuardClosesAConnectionThatNamesAnotherSite(t *testing.T) {
	reached := false
	site := startSite(t, publicHost, true, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	parsed, err := url.Parse(site)
	require.NoError(t, err)
	proxy := startGuardWith(t, guard.Config{
		Connect: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, parsed.Host)
		},
		MatchNames: true,
		Logger:     quiet(),
	})

	for named, opens := range map[string]bool{"open.example": true, "other.example": false, "": false} {
		reached = false
		client := throughGuard(t, proxy)
		client.Transport.(*http.Transport).TLSClientConfig.ServerName = named
		address := "https://open.example/"
		if named == "" {
			client.Transport.(*http.Transport).TLSClientConfig.ServerName = "127.0.0.9"
		}
		response, err := client.Get(address)
		if opens {
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
		} else {
			require.Error(t, err, named)
		}
		assert.Equal(t, opens, reached, named)
	}
}

func TestGuardSaysWhyItRefuses(t *testing.T) {
	proxy := startGuardWith(t, guard.Config{
		Refuse: func(*http.Request) error { return guard.Refusal{Status: http.StatusForbidden, Words: "not this one"} },
		Logger: quiet(),
	})
	response, err := throughGuard(t, proxy).Get("http://open.example/")
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	assert.Equal(t, http.StatusForbidden, response.StatusCode)
	assert.Equal(t, "not this one\n", string(body))
}
