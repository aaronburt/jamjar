package server

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func TestTheProvidersTurnedOnAreListedWithTheirNames(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	response := h.do(http.MethodGet, "/api/providers", "", h.setFirstPassword())

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.JSONEq(t, `{"providers":[{"id":"anthropic","name":"Anthropic"},{"id":"openai","name":"OpenAI"}]}`, response.Body.String())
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
	requireError(t, h.do(http.MethodGet, "/api/providers/openai/models", "", nil), http.StatusUnauthorized, "not_signed_in")
}
