package server

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/providers"
	"github.com/aaronburt/jamjar/internal/thinking"
)

type fakeModels struct {
	listed map[string][]string
}

func (f *fakeModels) Providers() []string {
	return []string{"anthropic", "openai"}
}

func (f *fakeModels) Models(_ context.Context, provider string) ([]string, error) {
	models, answered := f.listed[provider]
	if !answered {
		return nil, errors.New("the provider said no")
	}
	return models, nil
}

func (f *fakeModels) Thinking(_ context.Context, model string) (thinking.Choice, error) {
	switch model {
	case "openai/thinker":
		return thinking.Choice{Levels: []string{"none", "low", "high"}, Default: "high"}, nil
	case "anthropic/thinker":
		return thinking.Choice{Levels: []string{"high", "max"}}, nil
	case "openai/unsure":
		return thinking.Choice{Levels: []string{"low"}}, errors.New("the provider said no")
	}
	return thinking.Choice{}, nil
}

type fakeKeeper struct {
	saved map[string]string
}

func (f *fakeKeeper) List() []providers.Provider {
	return []providers.Provider{
		{ID: "openai", State: providers.On},
		{ID: "gemini", State: providers.Unreadable},
		{ID: "ollama", State: providers.On, Address: "http://10.0.0.5:11434"},
	}
}

func (f *fakeKeeper) Save(_ context.Context, id, value string) error {
	switch {
	case id == "made-up":
		return providers.ErrUnknown
	case value == "":
		return providers.ErrValue
	}
	f.saved[id] = value
	return nil
}

func (f *fakeKeeper) Remove(_ context.Context, id string) error {
	if _, saved := f.saved[id]; !saved {
		return providers.ErrUnknown
	}
	delete(f.saved, id)
	return nil
}

const providersShown = `{"providers":[
	{"id":"gemini","name":"Google Gemini","needs":"key","state":"unreadable"},
	{"id":"ollama","name":"Ollama","needs":"address","state":"on","address":"http://10.0.0.5:11434"},
	{"id":"openai","name":"OpenAI","needs":"key","state":"on"}
]}`

func TestProvidersAreListedWithWhatTheyNeedAndNoKey(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	response := h.do(http.MethodGet, "/api/providers", "", h.setFirstPassword())

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.JSONEq(t, providersShown, response.Body.String())
}

func TestAProviderIsSavedAndRemoved(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	saved := h.do(http.MethodPut, "/api/providers/openai", `{"value":"sk-secret"}`, cookie)
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	assert.JSONEq(t, providersShown, saved.Body.String())
	assert.Equal(t, map[string]string{"openai": "sk-secret"}, h.keeper.saved)

	removed := h.do(http.MethodDelete, "/api/providers/openai", "", cookie)
	require.Equal(t, http.StatusOK, removed.Code, removed.Body.String())
	assert.Empty(t, h.keeper.saved)

	requireError(t, h.do(http.MethodPut, "/api/providers/made-up", `{"value":"a"}`, cookie), http.StatusNotFound, "provider_unknown")
	requireError(t, h.do(http.MethodPut, "/api/providers/openai", `{"value":""}`, cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodDelete, "/api/providers/made-up", "", cookie), http.StatusNotFound, "provider_unknown")
}

func TestAProvidersModelsAreListed(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	h.models.listed = map[string][]string{"openai": {"first", "org/second"}, "anthropic": nil}

	assert.JSONEq(t, `{"models":["first","org/second"]}`, h.do(http.MethodGet, "/api/providers/openai/models", "", cookie).Body.String())
	assert.JSONEq(t, `{"models":[]}`, h.do(http.MethodGet, "/api/providers/anthropic/models", "", cookie).Body.String())
}

func TestAListThatCannotBeReadSaysSo(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	requireError(t, h.do(http.MethodGet, "/api/providers/openai/models", "", cookie), http.StatusBadGateway, "models_unavailable")
	requireError(t, h.do(http.MethodGet, "/api/providers/gemini/models", "", cookie), http.StatusNotFound, "provider_not_configured")
}

func TestProvidersNeedASession(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	h.setFirstPassword()

	requireError(t, h.do(http.MethodGet, "/api/providers", "", nil), http.StatusUnauthorized, "not_signed_in")
	requireError(t, h.do(http.MethodPut, "/api/providers/openai", `{"value":"sk"}`, nil), http.StatusUnauthorized, "not_signed_in")
	requireError(t, h.do(http.MethodDelete, "/api/providers/openai", "", nil), http.StatusUnauthorized, "not_signed_in")
	assert.Empty(t, h.keeper.saved)
	requireError(t, h.do(http.MethodGet, "/api/providers/openai/models", "", nil), http.StatusUnauthorized, "not_signed_in")
}
