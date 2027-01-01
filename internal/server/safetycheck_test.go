package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

type fakeChecker struct {
	*outside.Classifier
	questions []outside.Question
	rules     []outside.Rules
}

func (f *fakeChecker) Judge(_ context.Context, question outside.Question, rules outside.Rules) outside.Verdict {
	f.questions, f.rules = append(f.questions, question), append(f.rules, rules)
	return outside.Verdict{Verdict: store.VerdictRefused, Note: "Keep the originals."}
}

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

func TestATryJudgesTheUnsavedWordingAndSavesNothing(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	command := `{"message":"Rename my photos","kind":"command","call":"rm -r photos","classifier_relaxed_about":"","classifier_strict_about":"Deleting"}`

	requireError(t, h.do(http.MethodPost, "/api/safety-check/try", command, cookie), http.StatusConflict, "no_classifier_model")
	h.do(http.MethodPut, "/api/settings", `{"classifier_model":"openai/small","classifier_strictness":"strict"}`, cookie)
	requireError(t, h.do(http.MethodPost, "/api/safety-check/try", command, cookie), http.StatusConflict, "commands_not_checked")
	h.do(http.MethodPut, "/api/settings", `{"check_commands":true}`, cookie)
	requireError(t, h.do(http.MethodPost, "/api/safety-check/try", `{"message":"x","kind":"fly","call":"y"}`, cookie), http.StatusBadRequest, "invalid_request")

	tried := h.do(http.MethodPost, "/api/safety-check/try", command, cookie)
	require.Equal(t, http.StatusOK, tried.Code, tried.Body.String())
	assert.JSONEq(t, `{"verdict":"refused","note":"Keep the originals."}`, tried.Body.String())
	assert.Equal(t, []outside.Rules{{Strictness: outside.Strict, Strict: "Deleting", Commands: true}}, h.checker.rules)
	require.Len(t, h.checker.questions, 1)
	assert.Equal(t, []string{"Rename my photos"}, h.checker.questions[0].OwnerMessages)
	assert.JSONEq(t, `{"command":"rm -r photos"}`, string(h.checker.questions[0].Arguments))
	assert.Contains(t, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String(), `"classifier_strict_about":""`)
}
