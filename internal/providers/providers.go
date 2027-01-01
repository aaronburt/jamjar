package providers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/secrets"
)

const (
	Off        = "off"
	On         = "on"
	Unreadable = "unreadable"

	maxLength = 4096
)

var (
	ErrUnknown = errors.New("JamJar does not support this provider")
	ErrValue   = errors.New("not a usable key or address")
)

type Store interface {
	SealedProviders(ctx context.Context) (map[string][]byte, error)
	SaveProvider(ctx context.Context, id string, sealed []byte, at time.Time) error
	DeleteProvider(ctx context.Context, id string) error
}

type Models interface {
	Set(name string, provider llm.Provider) error
	Remove(name string)
}

type Provider struct {
	ID      string
	State   string
	Address string
}

type Keeper struct {
	store  Store
	vault  *secrets.Vault
	models Models
	now    func() time.Time

	mu    sync.Mutex
	saved map[string]Provider
}

func Load(ctx context.Context, store Store, vault *secrets.Vault, models Models, logger *slog.Logger, now func() time.Time) (*Keeper, error) {
	sealed, err := store.SealedProviders(ctx)
	if err != nil {
		return nil, err
	}
	keeper := &Keeper{store: store, vault: vault, models: models, now: now, saved: map[string]Provider{}}
	for id, secret := range sealed {
		value, err := vault.Open(id, secret)
		if err != nil {
			logger.Warn("a saved provider cannot be read, so its key is needed again in Settings. Was "+secrets.KeyVariable+" changed?", "provider", id)
			keeper.saved[id] = Provider{ID: id, State: Unreadable}
			continue
		}
		if err := keeper.turnOn(id, value); err != nil {
			return nil, err
		}
	}
	return keeper, nil
}

func (k *Keeper) List() []Provider {
	k.mu.Lock()
	defer k.mu.Unlock()
	listed := []Provider{}
	for _, id := range llm.Supported() {
		provider, saved := k.saved[id]
		if !saved {
			provider = Provider{ID: id, State: Off}
		}
		listed = append(listed, provider)
	}
	return listed
}

func (k *Keeper) Save(ctx context.Context, id, value string) error {
	if !llm.IsSupported(id) {
		return ErrUnknown
	}
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxLength || strings.ContainsFunc(value, func(letter rune) bool { return letter <= ' ' || letter > '~' }) {
		return ErrValue
	}
	if llm.NeedsAddress(id) && llm.CheckAddress(value) != nil {
		return ErrValue
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.store.SaveProvider(ctx, id, k.vault.Seal(id, value), k.now()); err != nil {
		return err
	}
	return k.turnOn(id, value)
}

func (k *Keeper) Remove(ctx context.Context, id string) error {
	if !llm.IsSupported(id) {
		return ErrUnknown
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.store.DeleteProvider(ctx, id); err != nil {
		return err
	}
	k.models.Remove(id)
	delete(k.saved, id)
	return nil
}

func (k *Keeper) turnOn(id, value string) error {
	shown, settings := Provider{ID: id, State: On}, llm.Provider{APIKey: value}
	if llm.NeedsAddress(id) {
		shown.Address, settings = value, llm.Provider{BaseURL: value}
	}
	if err := k.models.Set(id, settings); err != nil {
		return fmt.Errorf("turn on %s: %w", id, err)
	}
	k.saved[id] = shown
	return nil
}
