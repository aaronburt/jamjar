package passkeys

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/aaronburt/jamjar/internal/store"
)

const (
	requestLifetime = 5 * time.Minute
	maxPending      = 1000
	ownerName       = "JamJar owner"
)

var (
	ErrUnavailable = errors.New("passkeys need an https address with a domain name, or localhost")
	ErrExpired     = errors.New("the passkey request is unknown, used or too old")
	ErrRefused     = errors.New("the passkey was refused")
	ErrCopied      = errors.New("the passkey's use counter went backwards")
)

type Store interface {
	PasskeyUserID(ctx context.Context) ([]byte, error)
	Passkeys(ctx context.Context) ([]store.Passkey, error)
	AddPasskey(ctx context.Context, passkey store.Passkey) error
	UsePasskey(ctx context.Context, id string, credential []byte, at time.Time) (found bool, err error)
}

type Keeper struct {
	store    Store
	now      func() time.Time
	checker  *webauthn.WebAuthn
	signInMu sync.Mutex

	pendingMu sync.Mutex
	pending   []request
}

type request struct {
	session webauthn.SessionData
	asker   string
	expires time.Time
}

type owner struct {
	id          []byte
	credentials []webauthn.Credential
}

func (o owner) WebAuthnID() []byte                         { return o.id }
func (o owner) WebAuthnName() string                       { return ownerName }
func (o owner) WebAuthnDisplayName() string                { return ownerName }
func (o owner) WebAuthnCredentials() []webauthn.Credential { return o.credentials }

func New(database Store, publicURL *url.URL, now func() time.Time) (*Keeper, error) {
	keeper := &Keeper{store: database, now: now}
	if !canHavePasskeys(publicURL) {
		return keeper, nil
	}
	timeout := webauthn.TimeoutConfig{Timeout: requestLifetime, TimeoutUVD: requestLifetime}
	checker, err := webauthn.New(&webauthn.Config{
		RPID:          publicURL.Hostname(),
		RPDisplayName: "JamJar",
		RPOrigins:     []string{publicURL.Scheme + "://" + publicURL.Host},
		Timeouts:      webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("set up passkeys for %s: %w", publicURL, err)
	}
	keeper.checker = checker
	return keeper, nil
}

func canHavePasskeys(publicURL *url.URL) bool {
	host := publicURL.Hostname()
	if net.ParseIP(host) != nil {
		return false
	}
	return publicURL.Scheme == "https" || host == "localhost" || strings.HasSuffix(host, ".localhost")
}

func (k *Keeper) Available() bool {
	return k.checker != nil
}

func (k *Keeper) BeginAdding(ctx context.Context, asker string) (*protocol.CredentialCreation, error) {
	if !k.Available() {
		return nil, ErrUnavailable
	}
	owner, err := k.owner(ctx)
	if err != nil {
		return nil, err
	}
	options, session, err := k.checker.BeginRegistration(owner,
		webauthn.WithExclusions(webauthn.Credentials(owner.credentials).CredentialDescriptors()))
	if err != nil {
		return nil, fmt.Errorf("begin adding a passkey: %w", err)
	}
	k.remember(*session, asker)
	return options, nil
}

func (k *Keeper) Add(ctx context.Context, asker, name string, answer []byte) (store.Passkey, error) {
	if !k.Available() {
		return store.Passkey{}, ErrUnavailable
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return store.Passkey{}, refused(err)
	}
	session, known := k.take(parsed.Response.CollectedClientData.Challenge, asker)
	if !known {
		return store.Passkey{}, ErrExpired
	}
	owner, err := k.owner(ctx)
	if err != nil {
		return store.Passkey{}, err
	}
	credential, err := k.checker.CreateCredential(owner, session, parsed)
	if err != nil {
		return store.Passkey{}, refused(err)
	}
	encoded, err := json.Marshal(credential)
	if err != nil {
		return store.Passkey{}, fmt.Errorf("encode passkey: %w", err)
	}
	passkey := store.Passkey{ID: idOf(credential.ID), Name: name, Credential: encoded, CreatedAt: k.now()}
	if err := k.store.AddPasskey(ctx, passkey); err != nil {
		return store.Passkey{}, err
	}
	return passkey, nil
}

func (k *Keeper) BeginSigningIn() (*protocol.CredentialAssertion, error) {
	if !k.Available() {
		return nil, ErrUnavailable
	}
	options, session, err := k.checker.BeginDiscoverableLogin()
	if err != nil {
		return nil, fmt.Errorf("begin signing in with a passkey: %w", err)
	}
	k.remember(*session, "")
	return options, nil
}

func (k *Keeper) SignIn(ctx context.Context, answer []byte) error {
	if !k.Available() {
		return ErrUnavailable
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return refused(err)
	}
	session, known := k.take(parsed.Response.CollectedClientData.Challenge, "")
	if !known {
		return ErrExpired
	}
	k.signInMu.Lock()
	defer k.signInMu.Unlock()

	owner, err := k.owner(ctx)
	if err != nil {
		return err
	}
	find := func(_, userID []byte) (webauthn.User, error) {
		if !bytes.Equal(userID, owner.id) {
			return nil, errors.New("the passkey belongs to somebody else")
		}
		return owner, nil
	}
	_, credential, err := k.checker.ValidatePasskeyLogin(find, session, parsed)
	if err != nil {
		return refused(err)
	}
	if credential.Authenticator.CloneWarning {
		return ErrCopied
	}
	encoded, err := json.Marshal(credential)
	if err != nil {
		return fmt.Errorf("encode passkey: %w", err)
	}
	found, err := k.store.UsePasskey(ctx, idOf(credential.ID), encoded, k.now())
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: it was removed while signing in", ErrRefused)
	}
	return nil
}

func (k *Keeper) owner(ctx context.Context) (owner, error) {
	id, err := k.store.PasskeyUserID(ctx)
	if err != nil {
		return owner{}, err
	}
	kept, err := k.store.Passkeys(ctx)
	if err != nil {
		return owner{}, err
	}
	found := owner{id: id, credentials: make([]webauthn.Credential, len(kept))}
	for i, passkey := range kept {
		if err := json.Unmarshal(passkey.Credential, &found.credentials[i]); err != nil {
			return owner{}, fmt.Errorf("read passkey %s: %w", passkey.Name, err)
		}
	}
	return found, nil
}

func (k *Keeper) remember(session webauthn.SessionData, asker string) {
	k.pendingMu.Lock()
	defer k.pendingMu.Unlock()
	if len(k.pending) == maxPending {
		k.pending = append(k.pending[:0], k.pending[1:]...)
	}
	k.pending = append(k.pending, request{session: session, asker: asker, expires: k.now().Add(requestLifetime)})
}

func (k *Keeper) take(challenge, asker string) (webauthn.SessionData, bool) {
	k.pendingMu.Lock()
	defer k.pendingMu.Unlock()
	for i, each := range k.pending {
		if each.session.Challenge != challenge || each.asker != asker {
			continue
		}
		k.pending = append(k.pending[:i], k.pending[i+1:]...)
		return each.session, k.now().Before(each.expires)
	}
	return webauthn.SessionData{}, false
}

func refused(err error) error {
	var detailed *protocol.Error
	if errors.As(err, &detailed) {
		return fmt.Errorf("%w: %s: %s", ErrRefused, detailed.Details, detailed.DevInfo)
	}
	return fmt.Errorf("%w: %w", ErrRefused, err)
}

func idOf(credentialID []byte) string {
	return base64.RawURLEncoding.EncodeToString(credentialID)
}
