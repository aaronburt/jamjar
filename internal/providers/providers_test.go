package providers

import (
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/secrets"
	"github.com/aaronburt/jamjar/internal/store"
)

type fakeModels map[string]llm.Provider

func (f fakeModels) Set(name string, provider llm.Provider) error {
	f[name] = provider
	return nil
}

func (f fakeModels) Remove(name string) { delete(f, name) }

type world struct {
	t     *testing.T
	store *store.Store
}

func newWorld(t *testing.T) *world {
	t.Helper()
	database, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "jamjar.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	return &world{t: t, store: database}
}

func (w *world) start(digit string) (*Keeper, fakeModels) {
	w.t.Helper()
	vault, err := secrets.New(strings.Repeat(digit, 64))
	require.NoError(w.t, err)
	models := fakeModels{}
	keeper, err := Load(w.t.Context(), w.store, vault, models, slog.New(slog.NewJSONHandler(io.Discard, nil)), time.Now)
	require.NoError(w.t, err)
	return keeper, models
}

func stateOf(keeper *Keeper, id string) Provider {
	for _, provider := range keeper.List() {
		if provider.ID == id {
			return provider
		}
	}
	return Provider{}
}

func TestASavedKeyIsUsedAtOnceAndAfterARestartButNeverListedOrStoredAsText(t *testing.T) {
	w := newWorld(t)
	keeper, models := w.start("a")
	assert.Len(t, keeper.List(), 25)
	assert.Equal(t, Off, stateOf(keeper, "openai").State)

	require.NoError(t, keeper.Save(t.Context(), "openai", "  sk-first\n"))
	assert.Equal(t, llm.Provider{APIKey: "sk-first"}, models["openai"])
	require.NoError(t, keeper.Save(t.Context(), "openai", "sk-second"))
	require.NoError(t, keeper.Save(t.Context(), "ollama", "http://192.168.1.5:11434"))

	again, models := w.start("a")
	assert.Equal(t, fakeModels{"openai": {APIKey: "sk-second"}, "ollama": {BaseURL: "http://192.168.1.5:11434"}}, models)
	assert.Equal(t, Provider{ID: "openai", State: On}, stateOf(again, "openai"))
	assert.Equal(t, Provider{ID: "ollama", State: On, Address: "http://192.168.1.5:11434"}, stateOf(again, "ollama"))
	stored, err := w.store.SealedProviders(t.Context())
	require.NoError(t, err)
	assert.NotContains(t, string(stored["openai"]), "sk-second")
}

func TestARemovedProviderIsGoneAfterARestart(t *testing.T) {
	w := newWorld(t)
	keeper, models := w.start("a")
	require.NoError(t, keeper.Save(t.Context(), "openai", "sk-first"))

	require.NoError(t, keeper.Remove(t.Context(), "openai"))

	assert.Empty(t, models)
	assert.Equal(t, Off, stateOf(keeper, "openai").State)
	_, models = w.start("a")
	assert.Empty(t, models)
}

func TestAWrongMasterKeyMarksTheProviderAndTheOldOneBringsItBack(t *testing.T) {
	w := newWorld(t)
	keeper, _ := w.start("a")
	require.NoError(t, keeper.Save(t.Context(), "openai", "sk-first"))

	wrong, models := w.start("b")
	assert.Empty(t, models)
	assert.Equal(t, Unreadable, stateOf(wrong, "openai").State)

	_, models = w.start("a")
	assert.Equal(t, "sk-first", models["openai"].APIKey)

	wrong, models = w.start("b")
	require.NoError(t, wrong.Save(t.Context(), "openai", "sk-again"))
	assert.Equal(t, "sk-again", models["openai"].APIKey)
	assert.Equal(t, On, stateOf(wrong, "openai").State)
}

func TestUnusableKeysAddressesAndProvidersAreRefused(t *testing.T) {
	keeper, models := newWorld(t).start("a")

	require.ErrorIs(t, keeper.Save(t.Context(), "made-up", "key"), ErrUnknown)
	require.ErrorIs(t, keeper.Remove(t.Context(), "made-up"), ErrUnknown)
	for _, key := range []string{"", "  ", "two words", "line\nbreak", "ké", strings.Repeat("a", 4097)} {
		require.ErrorIs(t, keeper.Save(t.Context(), "openai", key), ErrValue, key)
	}
	for _, address := range []string{"localhost:11434", "ftp://192.168.1.5", "http://", "http://me:secret@192.168.1.5"} {
		require.ErrorIs(t, keeper.Save(t.Context(), "ollama", address), ErrValue, address)
	}
	assert.Empty(t, models)
}
