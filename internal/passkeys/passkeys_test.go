package passkeys

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/passkeys/passkeytest"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	home    = "https://jam.example.com"
	host    = "jam.example.com"
	session = "a session"
)

type fixture struct {
	t      *testing.T
	store  *store.Store
	keeper *Keeper
	now    time.Time
}

func newFixture(t *testing.T, address string) *fixture {
	t.Helper()
	database, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "jamjar.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	parsed, err := url.Parse(address)
	require.NoError(t, err)
	f := &fixture{t: t, store: database, now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}
	f.keeper, err = New(database, parsed, func() time.Time { return f.now })
	require.NoError(t, err)
	return f
}

func (f *fixture) askToAdd() []byte {
	f.t.Helper()
	options, err := f.keeper.BeginAdding(context.Background(), session)
	require.NoError(f.t, err)
	return asJSON(f.t, options)
}

func (f *fixture) askToSignIn() []byte {
	f.t.Helper()
	options, err := f.keeper.BeginSigningIn()
	require.NoError(f.t, err)
	return asJSON(f.t, options)
}

func (f *fixture) add(device *passkeytest.Device) {
	f.t.Helper()
	_, err := f.keeper.Add(context.Background(), session, "Laptop", []byte(device.Create(f.t, f.askToAdd())))
	require.NoError(f.t, err)
}

func (f *fixture) signIn(device *passkeytest.Device) error {
	f.t.Helper()
	return f.keeper.SignIn(context.Background(), []byte(device.Use(f.t, f.askToSignIn())))
}

func asJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return encoded
}

func TestAnAddedPasskeySignsInAndRemembersItsUse(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)
	f.add(device)
	device.Count = 4
	f.now = f.now.Add(time.Hour)

	require.NoError(t, f.signIn(device))

	kept, err := f.store.Passkeys(context.Background())
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, device.ID(), kept[0].ID)
	assert.Equal(t, "Laptop", kept[0].Name)
	require.NotNil(t, kept[0].LastUsedAt)
	assert.Equal(t, f.now, *kept[0].LastUsedAt)
}

func TestWhatTheBrowserIsAskedFor(t *testing.T) {
	f := newFixture(t, home)
	f.add(passkeytest.NewDevice(t, home, host))

	var adding struct {
		PublicKey struct {
			RP struct {
				ID string `json:"id"`
			} `json:"rp"`
			Timeout                int              `json:"timeout"`
			ExcludeCredentials     []map[string]any `json:"excludeCredentials"`
			AuthenticatorSelection struct {
				ResidentKey      string `json:"residentKey"`
				UserVerification string `json:"userVerification"`
			} `json:"authenticatorSelection"`
		} `json:"publicKey"`
	}
	require.NoError(t, json.Unmarshal(f.askToAdd(), &adding))
	assert.Equal(t, host, adding.PublicKey.RP.ID)
	assert.Equal(t, 300_000, adding.PublicKey.Timeout)
	assert.Len(t, adding.PublicKey.ExcludeCredentials, 1)
	assert.Equal(t, "required", adding.PublicKey.AuthenticatorSelection.ResidentKey)
	assert.Equal(t, "required", adding.PublicKey.AuthenticatorSelection.UserVerification)

	var signingIn struct {
		PublicKey map[string]any `json:"publicKey"`
	}
	require.NoError(t, json.Unmarshal(f.askToSignIn(), &signingIn))
	assert.Equal(t, "required", signingIn.PublicKey["userVerification"])
	assert.NotContains(t, signingIn.PublicKey, "allowCredentials")
}

func TestAPasskeyFromALockedDeviceIsRefused(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)
	device.Unlocked = false
	_, err := f.keeper.Add(context.Background(), session, "Laptop", []byte(device.Create(t, f.askToAdd())))
	require.ErrorIs(t, err, ErrRefused)

	device.Unlocked = true
	f.add(device)
	device.Unlocked = false
	require.ErrorIs(t, f.signIn(device), ErrRefused)
}

func TestAPasskeyUsedOnAnotherWebsiteIsRefused(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)
	f.add(device)

	device.Origin = "https://jam.example.net"
	require.ErrorIs(t, f.signIn(device), ErrRefused)
	device.Origin, device.Host = home, "jam.example.net"
	require.ErrorIs(t, f.signIn(device), ErrRefused)
}

func TestAnUnknownOrRemovedPasskeyIsRefused(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)
	f.add(device)
	stranger := passkeytest.NewDevice(t, home, host)
	stranger.Create(t, f.askToAdd())
	require.ErrorIs(t, f.signIn(stranger), ErrRefused)

	_, err := f.store.DeletePasskey(context.Background(), device.ID())
	require.NoError(t, err)
	require.ErrorIs(t, f.signIn(device), ErrRefused)
}

func TestACounterThatGoesBackwardsIsRefusedAsACopy(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)
	f.add(device)
	device.Count = 9
	require.NoError(t, f.signIn(device))

	device.Count = 3
	require.ErrorIs(t, f.signIn(device), ErrCopied)
	device.Count = 10
	require.NoError(t, f.signIn(device))
}

func TestARequestWorksOnceAndOnlyForFiveMinutes(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)
	f.add(device)

	answer := []byte(device.Use(t, f.askToSignIn()))
	require.NoError(t, f.keeper.SignIn(context.Background(), answer))
	require.ErrorIs(t, f.keeper.SignIn(context.Background(), answer), ErrExpired)

	answer = []byte(device.Use(t, f.askToSignIn()))
	f.now = f.now.Add(5 * time.Minute)
	require.ErrorIs(t, f.keeper.SignIn(context.Background(), answer), ErrExpired)
}

func TestARequestToAddBelongsToTheSessionThatAsked(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)

	_, err := f.keeper.Add(context.Background(), "another session", "Laptop", []byte(device.Create(t, f.askToAdd())))
	require.ErrorIs(t, err, ErrExpired)
	_, err = f.keeper.Add(context.Background(), session, "Laptop", []byte(device.Create(t, f.askToSignIn())))
	require.ErrorIs(t, err, ErrExpired)
}

func TestTheOldestRequestIsDroppedPastTheLimit(t *testing.T) {
	f := newFixture(t, home)
	device := passkeytest.NewDevice(t, home, host)
	f.add(device)
	first := []byte(device.Use(t, f.askToSignIn()))
	second := []byte(device.Use(t, f.askToSignIn()))
	for range maxPending - 1 {
		f.askToSignIn()
	}

	require.ErrorIs(t, f.keeper.SignIn(context.Background(), first), ErrExpired)
	require.NoError(t, f.keeper.SignIn(context.Background(), second))
}

func TestAnUnreadableAnswerIsRefused(t *testing.T) {
	f := newFixture(t, home)

	require.ErrorIs(t, f.keeper.SignIn(context.Background(), []byte(`{}`)), ErrRefused)
	_, err := f.keeper.Add(context.Background(), session, "Laptop", []byte(`null`))
	require.ErrorIs(t, err, ErrRefused)
}

func TestPasskeysNeedASecureAddressWithAName(t *testing.T) {
	for address, available := range map[string]bool{
		"http://localhost:8080":      true,
		"http://jamjar.localhost":    true,
		"https://jam.example.com":    true,
		"https://jam.local:8443":     true,
		"http://jam.local":           false,
		"http://127.0.0.1:8080":      false,
		"https://192.168.1.20":       false,
		"https://[fd00::1]:8080":     false,
		"http://localhost.evil.test": false,
	} {
		t.Run(address, func(t *testing.T) {
			f := newFixture(t, address)
			assert.Equal(t, available, f.keeper.Available())
			if !available {
				_, err := f.keeper.BeginSigningIn()
				require.ErrorIs(t, err, ErrUnavailable)
				_, err = f.keeper.BeginAdding(context.Background(), session)
				require.ErrorIs(t, err, ErrUnavailable)
			}
		})
	}
}
