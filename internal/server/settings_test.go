package server

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettingsStartWithNoDefaultModel(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	response := h.do(http.MethodGet, "/api/settings", "", cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":""}}`, response.Body.String())
}

func TestTheDefaultModelCanBeSetAndReadBack(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	changed := h.do(http.MethodPut, "/api/settings", `{"default_model":"anthropic/test-model"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"anthropic/test-model"}}`, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"anthropic/test-model"}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
}

func TestADefaultModelNeedsAProviderWithAKey(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	for _, model := range []string{"gemini/test-model", "mistral/test-model"} {
		response := h.do(http.MethodPut, "/api/settings", `{"default_model":"`+model+`"}`, cookie)
		require.Equal(t, http.StatusBadRequest, response.Code, model)
		assert.Equal(t, "provider_not_configured", readError(t, response).Error.Code, model)
	}
	assert.JSONEq(t, `{"settings":{"default_model":""}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
}

func TestADefaultModelMustBeNamedAsProviderAndModel(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	for _, body := range []string{`{}`, `{"default_model":""}`, `{"default_model":"test-model"}`, `{"default_model":"openai/"}`, `{"default_model":"openai/test-model","other":1}`} {
		response := h.do(http.MethodPut, "/api/settings", body, cookie)
		require.Equal(t, http.StatusBadRequest, response.Code, body)
		assert.Equal(t, "invalid_request", readError(t, response).Error.Code, body)
	}
}

func TestSettingsNeedASession(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	h.setFirstPassword()

	requireError(t, h.do(http.MethodGet, "/api/settings", "", nil), http.StatusUnauthorized, "not_signed_in")
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"default_model":"openai/test-model"}`, nil), http.StatusUnauthorized, "not_signed_in")
}
