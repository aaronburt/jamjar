package internet_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/internet"
)

const key = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

var noon = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func TestEachLevelOpensItsOwnSites(t *testing.T) {
	opened := []string{"github.com"}
	for _, test := range []struct {
		level, site, port string
		opens             bool
	}{
		{internet.Offline, "pypi.org", "443", false},
		{internet.Offline, "github.com", "443", false},
		{internet.Limited, "pypi.org", "443", true},
		{internet.Limited, "files.pythonhosted.org", "443", true},
		{internet.Limited, "registry.npmjs.org", "443", true},
		{internet.Limited, "pypi.org", "80", false},
		{internet.Limited, "upload.pypi.org", "443", false},
		{internet.Limited, "github.com", "443", true},
		{internet.Limited, "github.com", "80", true},
		{internet.Limited, "github.com", "22", false},
		{internet.Limited, "gist.github.com", "443", false},
		{internet.Limited, "example.com", "443", false},
		{internet.Full, "example.com", "443", true},
		{internet.Full, "example.com", "80", true},
		{internet.Full, "example.com", "25", false},
		{"", "pypi.org", "443", false},
	} {
		access := internet.Access{Level: test.level, Sites: opened}
		assert.Equal(t, test.opens, access.Opens(test.site, test.port), "%+v", test)
	}
}

func TestASiteIsAPlainName(t *testing.T) {
	for name, is := range map[string]bool{
		"github.com": true, "a.b.example.co.uk": true, "xn--bcher-kva.example": true, "my_files.example.com": true,
		"": false, "localhost": false, "127.0.0.1": false, "::1": false, "2130706433": false, "github.com:443": false,
		"https://github.com": false, "*.github.com": false, "GitHub.com": false, "-a.example": false, "a..example": false,
		strings.Repeat("a.", 130) + "com": false,
	} {
		assert.Equal(t, is, internet.IsSite(name), name)
	}
}

func TestAPassHoldsUntilItsTimeAndOnlyUnchanged(t *testing.T) {
	pass := internet.Pass{JobID: 7, Access: internet.Access{Level: internet.Limited, Sites: []string{"github.com"}}, Until: noon.Add(time.Minute)}
	signed, err := internet.Sign(key, pass)
	require.NoError(t, err)

	read, err := internet.Read(key, signed, noon)
	require.NoError(t, err)
	assert.Equal(t, pass, read)

	_, err = internet.Read(key, signed, noon.Add(time.Minute))
	assert.Error(t, err, "late")
	_, err = internet.Read(strings.Repeat("0", 64), signed, noon)
	assert.Error(t, err, "another key")
	_, mark, _ := strings.Cut(signed, ".")
	wider, err := internet.Sign(strings.Repeat("0", 64), internet.Pass{JobID: 7, Access: internet.Access{Level: internet.Full}, Until: pass.Until})
	require.NoError(t, err)
	body, _, _ := strings.Cut(wider, ".")
	for _, text := range []string{"", ".", "x", body + "." + mark} {
		_, err = internet.Read(key, text, noon)
		assert.Error(t, err, text)
	}
}

type chats map[int64]internet.Access

func (c chats) Internet(_ context.Context, jobID int64) (internet.Access, error) {
	return c[jobID], nil
}

func TestAnOfflineChatGetsNoPass(t *testing.T) {
	issuer := internet.Issuer{Key: key, Chats: chats{1: {Level: internet.Offline}, 2: {Level: internet.Full}}, Now: func() time.Time { return noon }}
	none, err := issuer.Pass(t.Context(), 1, time.Minute)
	require.NoError(t, err)
	assert.Empty(t, none)

	signed, err := issuer.Pass(t.Context(), 2, 2*time.Minute)
	require.NoError(t, err)
	pass, err := internet.Read(key, signed, noon)
	require.NoError(t, err)
	assert.Equal(t, internet.Full, pass.Level)
	assert.Equal(t, noon.Add(3*time.Minute), pass.Until)
}
