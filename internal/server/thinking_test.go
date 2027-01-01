package server

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestThinkingAnswersTheLevelsAModelTakes(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	for model, wanted := range map[string]string{
		"openai/thinker":      `{"levels":["none","low","high"],"default":"high"}`,
		"openai/plain":        `{"levels":[],"default":""}`,
		"openai/unsure":       `{"levels":["low"],"default":""}`,
		"anthropic/org%2Fbig": `{"levels":[],"default":""}`,
	} {
		response := h.do(http.MethodGet, "/api/thinking?model="+model, "", cookie)
		require.Equal(t, http.StatusOK, response.Code, model)
		assert.JSONEq(t, wanted, response.Body.String(), model)
	}
	requireError(t, h.do(http.MethodGet, "/api/thinking?model=mistral/m", "", cookie), http.StatusBadRequest, "provider_not_configured")
	requireError(t, h.do(http.MethodGet, "/api/thinking", "", cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodGet, "/api/thinking?model=openai/thinker", "", nil), http.StatusUnauthorized, "not_signed_in")
}

func TestAChatsThinkingCanChangeAndSurvivesAModelThatTakesIt(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")
	change := func(body string) jobBody {
		response := h.do(http.MethodPut, "/api/jobs/"+job.ID, body, cookie)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		return decode[jobResponse](t, response).Job
	}
	assert.Empty(t, job.Thinking)

	assert.Equal(t, "high", change(`{"model":"openai/thinker","thinking":"high"}`).Thinking)
	assert.Equal(t, "high", change(`{"web":false}`).Thinking)
	assert.Equal(t, "high", change(`{"model":"anthropic/thinker"}`).Thinking)
	assert.Equal(t, "max", change(`{"thinking":"max"}`).Thinking)
	requireError(t, h.do(http.MethodPut, "/api/jobs/"+job.ID, `{"thinking":"low"}`, cookie), http.StatusBadRequest, "invalid_request")
	assert.Empty(t, change(`{"model":"openai/thinker"}`).Thinking)
	change(`{"thinking":"low"}`)
	assert.Empty(t, change(`{"thinking":""}`).Thinking)
}

func TestANewChatStartsWithTheThinkingSetForNewChats(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	saved := h.do(http.MethodPut, "/api/settings", `{"default_model":"openai/thinker","default_model_thinking":"high"}`, cookie)
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	start := func(body string) jobBody {
		response := h.do(http.MethodPost, "/api/jobs", body, cookie)
		require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
		return decode[jobResponse](t, response).Job
	}

	assert.Equal(t, "high", start(`{"message":"one"}`).Thinking)
	assert.Equal(t, "low", start(`{"message":"two","thinking":"low"}`).Thinking)
	assert.Empty(t, start(`{"message":"three","thinking":""}`).Thinking)
	assert.Equal(t, "high", start(`{"message":"four","model":"anthropic/thinker"}`).Thinking)
	assert.Empty(t, start(`{"message":"five","model":"openai/plain"}`).Thinking)
	requireError(t, h.do(http.MethodPost, "/api/jobs", `{"message":"six","thinking":"loud"}`, cookie), http.StatusBadRequest, "invalid_request")
}

func TestEveryModelSettingHasItsOwnThinking(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	for _, setting := range []string{"default_model", "classifier_model", "title_model", "heading_model"} {
		requireError(t, h.do(http.MethodPut, "/api/settings", `{"`+setting+`_thinking":"low"}`, cookie), http.StatusBadRequest, "invalid_request")

		both := h.do(http.MethodPut, "/api/settings", `{"`+setting+`":"openai/thinker","`+setting+`_thinking":"low"}`, cookie)
		require.Equal(t, http.StatusOK, both.Code, both.Body.String())
		assert.Contains(t, both.Body.String(), `"`+setting+`_thinking":"low"`)

		moved := h.do(http.MethodPut, "/api/settings", `{"`+setting+`":"anthropic/thinker"}`, cookie)
		assert.Contains(t, moved.Body.String(), `"`+setting+`_thinking":""`)
	}
}
