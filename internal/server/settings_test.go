package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/agent"
)

const untouchedInstructions = `,"service_name":"","instructions":"` + agent.StandingInstructions + `","default_instructions":"` + agent.StandingInstructions + `","note_length":500,"memory_size":8192,"search_results":50,"heading_model":"","suggested_heading":true,"heading_morning":"05:00","heading_afternoon":"12:00","heading_evening":"17:00","heading_night":"22:00","heading_chats":10,"time_zone":""`

func TestSettingsStartWithNoDefaultModel(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	response := h.do(http.MethodGet, "/api/settings", "", cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"","classifier_model":"","classifier_strictness":"balanced","web_access":true,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, response.Body.String())
}

func TestTheDefaultModelCanBeSetAndReadBack(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	changed := h.do(http.MethodPut, "/api/settings", `{"default_model":"anthropic/test-model"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"anthropic/test-model","classifier_model":"","classifier_strictness":"balanced","web_access":true,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"anthropic/test-model","classifier_model":"","classifier_strictness":"balanced","web_access":true,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
}

func TestADefaultModelNeedsAProviderWithAKey(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	for _, model := range []string{"gemini/test-model", "mistral/test-model"} {
		response := h.do(http.MethodPut, "/api/settings", `{"default_model":"`+model+`"}`, cookie)
		require.Equal(t, http.StatusBadRequest, response.Code, model)
		assert.Equal(t, "provider_not_configured", readError(t, response).Error.Code, model)
	}
	assert.JSONEq(t, `{"settings":{"default_model":"","classifier_model":"","classifier_strictness":"balanced","web_access":true,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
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

func TestTheClassifierSettingsChangeOneAtATime(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	changed := h.do(http.MethodPut, "/api/settings", `{"classifier_strictness":"strict"}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	changed = h.do(http.MethodPut, "/api/settings", `{"web_access":false}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"openai/test-model","classifier_model":"","classifier_strictness":"strict","web_access":false,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())

	changed = h.do(http.MethodPut, "/api/settings", `{"web_access":true}`, cookie)
	assert.JSONEq(t, `{"settings":{"default_model":"openai/test-model","classifier_model":"","classifier_strictness":"strict","web_access":true,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())
}

func TestABadClassifierSettingChangesNothing(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	for _, body := range []string{`{"web_access":false,"classifier_strictness":"none"}`, `{"web_access":false,"classifier_model":"small"}`, `{"web_access":"off"}`} {
		requireError(t, h.do(http.MethodPut, "/api/settings", body, cookie), http.StatusBadRequest, "invalid_request")
	}
	assert.JSONEq(t, `{"settings":{"default_model":"openai/test-model","classifier_model":"","classifier_strictness":"balanced","web_access":true,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
}

func TestTheTwoNumbersAreKeptWithinTheirLimits(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	for _, body := range []string{`{"jobs_at_once":0}`, `{"jobs_at_once":11}`, `{"jobs_at_once":2.5}`, `{"pause_after":9}`, `{"pause_after":501}`, `{"note_length":99}`, `{"memory_size":2047}`, `{"memory_size":65537}`, `{"search_results":201}`} {
		requireError(t, h.do(http.MethodPut, "/api/settings", body, cookie), http.StatusBadRequest, "invalid_request")
	}
	changed := h.do(http.MethodPut, "/api/settings", `{"jobs_at_once":10,"pause_after":500}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Contains(t, changed.Body.String(), `"jobs_at_once":10,"pause_after":500`)
}

func TestTheClassifierModelIsSetLikeTheDefaultModel(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	requireError(t, h.do(http.MethodPut, "/api/settings", `{"classifier_model":"small"}`, cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"classifier_model":"gemini/small"}`, cookie), http.StatusBadRequest, "provider_not_configured")
	changed := h.do(http.MethodPut, "/api/settings", `{"classifier_model":"openai/small"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"","classifier_model":"openai/small","classifier_strictness":"balanced","web_access":true,"jobs_at_once":3,"pause_after":50,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())
}

func TestFoldingStepsCanBeSwitchedOffAndOn(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	for _, folded := range []string{"false", "true"} {
		changed := h.do(http.MethodPut, "/api/settings", `{"fold_steps":`+folded+`}`, cookie)
		require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
		assert.Contains(t, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String(), `"fold_steps":`+folded)
	}
}

func TestTheTitleModelAndAutomaticSummariesCanBeChanged(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	changed := h.do(http.MethodPut, "/api/settings", `{"title_model":"openai/small","automatic_summaries":false}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Contains(t, changed.Body.String(), `"title_model":"openai/small","automatic_summaries":false`)
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"title_model":"mistral/small"}`, cookie), http.StatusBadRequest, "provider_not_configured")
}

func TestTheOwnersNameIsKeptTrimmed(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	changed := h.do(http.MethodPut, "/api/settings", `{"owner_name":"  Zoë \n O'Neil "}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Contains(t, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String(), `"owner_name":"Zoë O'Neil"`)
	assert.Equal(t, http.StatusOK, h.do(http.MethodPut, "/api/settings", `{"owner_name":"`+strings.Repeat("é", 50)+`"}`, cookie).Code)
	for _, refused := range []string{"", "   ", strings.Repeat("é", 51)} {
		requireError(t, h.do(http.MethodPut, "/api/settings", `{"owner_name":"`+refused+`"}`, cookie), http.StatusBadRequest, "invalid_request")
	}
}

func TestTheServicesOwnNameCanBeSetAndEmptied(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	for given, kept := range map[string]string{" Aunt \n Marmalade ": "Aunt Marmalade", strings.Repeat("é", 30): strings.Repeat("é", 30), "  ": "", "": ""} {
		body, err := json.Marshal(map[string]string{"service_name": given})
		require.NoError(t, err)
		changed := h.do(http.MethodPut, "/api/settings", string(body), cookie)
		require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
		assert.Contains(t, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String(), `"service_name":"`+kept+`"`)
	}
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"service_name":"`+strings.Repeat("é", 31)+`"}`, cookie), http.StatusBadRequest, "invalid_request")
}

func TestTheSuggestedHeadingCanBeSetUpAndIsReadWithTheSettings(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	h.headings.heading = "Morning, Sam."

	changed := h.do(http.MethodPut, "/api/settings", `{"heading_model":"openai/small","suggested_heading":false,"heading_night":"23:30","heading_chats":5,"time_zone":"Europe/London"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Equal(t, 1, h.headings.woken)
	read := h.do(http.MethodGet, "/api/settings", "", cookie).Body.String()
	assert.Contains(t, read, `"heading_model":"openai/small","suggested_heading":false`)
	assert.Contains(t, read, `"heading_night":"23:30","heading_chats":5,"time_zone":"Europe/London"`)
	assert.Contains(t, read, `"heading":"Morning, Sam."`)

	for _, bad := range []string{`{"heading_night":"25:00"}`, `{"heading_morning":""}`, `{"heading_chats":0}`, `{"heading_chats":51}`, `{"time_zone":"Mars/Base"}`, `{"time_zone":"Local"}`} {
		requireError(t, h.do(http.MethodPut, "/api/settings", bad, cookie), http.StatusBadRequest, "invalid_request")
	}
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"heading_model":"mistral/small"}`, cookie), http.StatusBadRequest, "provider_not_configured")
}
