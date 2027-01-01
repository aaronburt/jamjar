package filter

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/jamjar/internal/guard"
	"github.com/aaronburt/jamjar/internal/internet"
)

const (
	passHeader   = "Proxy-Authorization"
	passScheme   = "Basic "
	lookupPeriod = 5 * time.Second
)

type Config struct {
	Key     string
	OwnSite string
	Look    func(ctx context.Context, network, host string) ([]netip.Addr, error)
	Connect func(ctx context.Context, network, address string) (net.Conn, error)
	Logger  *slog.Logger
	Now     func() time.Time
}

type filter struct {
	config Config
}

func New(config Config) http.Handler {
	f := &filter{config: config}
	return guard.New(guard.Config{
		Allowed:    f.allows,
		Refuse:     f.refuse,
		MatchNames: true,
		Connect:    config.Connect,
		Logger:     config.Logger,
	})
}

func (f *filter) refuse(r *http.Request) error {
	pass, err := internet.Read(f.config.Key, passIn(r), f.config.Now())
	if err != nil {
		return guard.Refusal{Status: http.StatusProxyAuthRequired, Words: "This chat has no internet."}
	}
	address, usualPort := r.URL.Host, "80"
	if r.Method == http.MethodConnect {
		address, usualPort = r.Host, "443"
	}
	site, port := internet.Split(address, usualPort)
	if site != f.config.OwnSite && internet.IsSite(site) && pass.Opens(site, port) {
		return nil
	}
	f.config.Logger.InfoContext(r.Context(), "refused a site", "job", pass.JobID, "level", pass.Level, "site", site, "port", port)
	return guard.Refusal{Status: http.StatusForbidden, Words: fmt.Sprintf("%s is not open to this chat.", site)}
}

func passIn(r *http.Request) string {
	encoded, _ := strings.CutPrefix(r.Header.Get(passHeader), passScheme)
	plain, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	_, pass, _ := strings.Cut(string(plain), ":")
	return pass
}

func (f *filter) allows(address netip.Addr) bool {
	if !guard.IsPublic(address) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupPeriod)
	defer cancel()
	own, err := f.config.Look(ctx, "ip", f.config.OwnSite)
	var missing *net.DNSError
	if errors.As(err, &missing) && missing.IsNotFound {
		return true
	}
	if err != nil {
		f.config.Logger.Error("JamJar's own address could not be looked up, so nothing opens", "error", err)
		return false
	}
	return !slices.ContainsFunc(own, func(each netip.Addr) bool { return each.Unmap() == address.Unmap() })
}
