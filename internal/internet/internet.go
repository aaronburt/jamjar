package internet

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/jamjar/internal/guard"
)

const (
	Offline = "offline"
	Limited = "limited"
	Full    = "full"

	KeyVariable   = "JAMJAR_FILTER_KEY"
	FilterAddress = "jamjar-sandbox-filter:8084"

	passUser      = "chat"
	passSpare     = time.Minute
	keyLength     = 64
	maxSiteLength = 253
	plainPort     = "80"
	securePort    = "443"
)

var (
	Levels = []string{Offline, Limited, Full}

	packageSites = []string{"pypi.org", "files.pythonhosted.org", "registry.npmjs.org"}

	siteForm = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

	errPass = errors.New("the pass is missing, wrong or out of date")
)

type Access struct {
	Level string   `json:"level"`
	Sites []string `json:"sites,omitempty"`
}

type Pass struct {
	JobID int64 `json:"job_id"`
	Access
	Until time.Time `json:"until"`
}

func IsSite(name string) bool {
	return len(name) <= maxSiteLength && siteForm.MatchString(name)
}

func (a Access) Opens(site, port string) bool {
	switch a.Level {
	case Full:
		return port == plainPort || port == securePort
	case Limited:
		return port == securePort && slices.Contains(packageSites, site) ||
			(port == plainPort || port == securePort) && slices.Contains(a.Sites, site)
	default:
		return false
	}
}

func CheckKey(key string) error {
	if _, err := hex.DecodeString(key); err != nil || len(key) != keyLength {
		return fmt.Errorf("%s must be %d hex characters: run ./scripts/setup.sh to write one", KeyVariable, keyLength)
	}
	return nil
}

func Sign(key string, pass Pass) (string, error) {
	plain, err := json.Marshal(pass)
	if err != nil {
		return "", fmt.Errorf("write a pass: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(plain) + "." + base64.RawURLEncoding.EncodeToString(seal(key, plain)), nil
}

func Read(key, text string, now time.Time) (Pass, error) {
	body, mark, _ := strings.Cut(text, ".")
	plain, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return Pass{}, errPass
	}
	given, err := base64.RawURLEncoding.DecodeString(mark)
	if err != nil || !hmac.Equal(given, seal(key, plain)) {
		return Pass{}, errPass
	}
	var pass Pass
	if err := json.Unmarshal(plain, &pass); err != nil || !now.Before(pass.Until) {
		return Pass{}, errPass
	}
	return pass, nil
}

func seal(key string, plain []byte) []byte {
	mark := hmac.New(sha256.New, []byte(key))
	mark.Write(plain)
	return mark.Sum(nil)
}

func ProxyAddress(pass string) string {
	return (&url.URL{Scheme: "http", User: url.UserPassword(passUser, pass), Host: FilterAddress}).String()
}

type Chats interface {
	Internet(ctx context.Context, jobID int64) (Access, error)
}

type Issuer struct {
	Key   string
	Chats Chats
	Now   func() time.Time
}

func (i Issuer) Pass(ctx context.Context, jobID int64, lasts time.Duration) (string, error) {
	access, err := i.Chats.Internet(ctx, jobID)
	if err != nil || access.Level == Offline {
		return "", err
	}
	return Sign(i.Key, Pass{JobID: jobID, Access: access, Until: i.Now().Add(lasts + passSpare)})
}

func Split(address, usualPort string) (site, port string) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		host, port = address, usualPort
	}
	return guard.SiteName(host), port
}
