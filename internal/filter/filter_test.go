package filter

import (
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
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/internet"
)

const key = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

var noon = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestTheFilterFollowsEachPass(t *testing.T) {
	var seen http.Header
	answer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		_, _ = io.WriteString(w, "hello")
	})
	plain, secure := httptest.NewServer(answer), httptest.NewTLSServer(answer)
	t.Cleanup(plain.Close)
	t.Cleanup(secure.Close)
	proxy := httptest.NewServer(New(Config{
		Key:     key,
		OwnSite: "jam.example",
		Connect: func(ctx context.Context, network, address string) (net.Conn, error) {
			place := plain.Listener.Addr()
			if _, port, _ := net.SplitHostPort(address); port == "443" {
				place = secure.Listener.Addr()
			}
			return (&net.Dialer{}).DialContext(ctx, network, place.String())
		},
		Logger: quiet(),
		Now:    func() time.Time { return noon },
	}))
	t.Cleanup(proxy.Close)
	place, err := url.Parse(proxy.URL)
	require.NoError(t, err)

	get := func(level, address string) (int, error) {
		signed, err := internet.Sign(key, internet.Pass{JobID: 1, Access: internet.Access{Level: level, Sites: []string{"github.com"}}, Until: noon.Add(time.Minute)})
		require.NoError(t, err)
		through := *place
		if level != "" {
			through.User = url.UserPassword("chat", signed)
		}
		client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(&through), TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
		defer client.CloseIdleConnections()
		response, err := client.Get(address)
		if err != nil {
			return 0, err
		}
		return response.StatusCode, response.Body.Close()
	}

	for _, test := range []struct {
		level, address string
		opens          bool
	}{
		{internet.Limited, "https://pypi.org/simple/", true},
		{internet.Limited, "https://GitHub.com/", true},
		{internet.Limited, "http://github.com/", true},
		{internet.Limited, "https://example.com/", false},
		{internet.Limited, "http://example.com/", false},
		{internet.Full, "https://example.com/", true},
		{internet.Full, "http://example.com/", true},
		{internet.Full, "https://jam.example/", false},
		{internet.Full, "http://JAM.example./", false},
		{internet.Full, "https://1.1.1.1/", false},
		{internet.Full, "http://localhost/", false},
		{internet.Full, "https://example.com:8443/", false},
		{"", "https://pypi.org/", false},
		{"", "http://pypi.org/", false},
	} {
		seen = nil
		status, err := get(test.level, test.address)
		if test.opens {
			require.NoError(t, err, "%+v", test)
			assert.Equal(t, http.StatusOK, status, "%+v", test)
			assert.NotContains(t, seen, passHeader)
			continue
		}
		assert.True(t, err != nil || status == http.StatusForbidden || status == http.StatusProxyAuthRequired, "%+v: %d", test, status)
		assert.Nil(t, seen, "%+v", test)
	}
}

func TestAMissingPassIsAskedFor(t *testing.T) {
	answer := httptest.NewRecorder()
	New(Config{Key: key, Logger: quiet(), Now: time.Now}).ServeHTTP(answer, httptest.NewRequest(http.MethodGet, "http://pypi.org/", nil))
	assert.Equal(t, http.StatusProxyAuthRequired, answer.Code)
	assert.Contains(t, answer.Header().Get("Proxy-Authenticate"), "Basic")
}

func TestNoAddressLeadsHome(t *testing.T) {
	own := netip.MustParseAddr("93.184.215.14")
	for name, test := range map[string]struct {
		look    func() ([]netip.Addr, error)
		address string
		allowed bool
	}{
		"a public site":             {func() ([]netip.Addr, error) { return []netip.Addr{own}, nil }, "1.1.1.1", true},
		"JamJar by another name":    {func() ([]netip.Addr, error) { return []netip.Addr{own}, nil }, "93.184.215.14", false},
		"JamJar in its longer form": {func() ([]netip.Addr, error) { return []netip.Addr{own}, nil }, "::ffff:93.184.215.14", false},
		"the home network":          {func() ([]netip.Addr, error) { return nil, nil }, "192.168.1.1", false},
		"JamJar has no public name": {func() ([]netip.Addr, error) { return nil, &net.DNSError{IsNotFound: true} }, "1.1.1.1", true},
		"JamJar can't be looked up": {func() ([]netip.Addr, error) { return nil, &net.DNSError{IsTimeout: true} }, "1.1.1.1", false},
	} {
		f := &filter{config: Config{OwnSite: "jam.example", Logger: quiet(), Look: func(context.Context, string, string) ([]netip.Addr, error) { return test.look() }}}
		assert.Equal(t, test.allowed, f.allows(netip.MustParseAddr(test.address)), name)
	}
}
