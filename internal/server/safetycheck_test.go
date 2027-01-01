package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheOwnersRulesAreSavedAndShownInTheInstructions(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	changed := h.do(http.MethodPut, "/api/settings", `{"classifier_relaxed_about":" News sites ","classifier_strict_about":"Shops","check_commands":true}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Contains(t, changed.Body.String(), `"classifier_relaxed_about":"News sites","classifier_strict_about":"Shops","check_commands":true`)

	shown := h.do(http.MethodGet, "/api/safety-check/instructions", "", cookie)
	require.Equal(t, http.StatusOK, shown.Code, shown.Body.String())
	assert.Contains(t, shown.Body.String(), `{"text":"The owner is relaxed about: News sites","own":true},{"text":"The owner is strict about: Shops","own":true}`)

	emptied := h.do(http.MethodPut, "/api/settings", `{"classifier_relaxed_about":"","classifier_strict_about":""}`, cookie)
	assert.Contains(t, emptied.Body.String(), `"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":true`)
}

func TestTheOwnersRulesHoldAThousandCharacters(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	assert.Equal(t, http.StatusOK, h.do(http.MethodPut, "/api/settings", `{"classifier_strict_about":"`+strings.Repeat("é", 1000)+`"}`, cookie).Code)
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"classifier_strict_about":"`+strings.Repeat("é", 1001)+`"}`, cookie), http.StatusBadRequest, "invalid_request")
}
