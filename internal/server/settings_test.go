package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/titles"
)

const untouchedNumbers = `{
	"jobs_at_once":{"value":3,"start":3,"least":1,"most":10},
	"pause_after":{"value":50,"start":50,"least":10,"most":500},
	"reply_length":{"value":8192,"start":8192,"least":1024,"most":128000},
	"retries":{"value":3,"start":3,"least":0,"most":10},
	"step_output":{"value":32000,"start":32000,"least":4000,"most":200000},
	"command_seconds":{"value":120,"start":120,"least":10,"most":3600},
	"ask_after_refusals":{"value":2,"start":2,"least":1,"most":5},
	"reply_wait_seconds":{"value":300,"start":300,"least":30,"most":1800},
	"note_length":{"value":500,"start":500,"least":100,"most":2000},
	"memory_size":{"value":8192,"start":8192,"least":2048,"most":65536},
	"search_results":{"value":50,"start":50,"least":10,"most":200},
	"title_minutes":{"value":30,"start":30,"least":5,"most":1440},
	"largest_file_mb":{"value":100,"start":100,"least":1,"most":1000},
	"files_per_message":{"value":20,"start":20,"least":1,"most":100},
	"keep_unsent_hours":{"value":24,"start":24,"least":1,"most":720},
	"web_results":{"value":10,"start":10,"least":1,"most":30},
	"page_seconds":{"value":30,"start":30,"least":5,"most":120},
	"page_text":{"value":24000,"start":24000,"least":2000,"most":200000},
	"session_hours":{"value":24,"start":24,"least":1,"most":720},
	"wrong_passwords":{"value":10,"start":10,"least":3,"most":20},
	"password_wait_minutes":{"value":5,"start":5,"least":5,"most":60},
	"shortest_password":{"value":15,"start":15,"least":12,"most":64},
	"heading_chats":{"value":10,"start":10,"least":1,"most":50}
}`

var startingTitleInstructions = inJSON(titles.StartingInstructions)

func inJSON(text string) string {
	encoded, err := json.Marshal(text)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

var untouchedInstructions = `,"default_model_thinking":"","classifier_model_thinking":"","title_model_thinking":"","heading_model_thinking":"","service_name":"","agent_name":"","reply_style":"visual","logo":"","instructions":"` + agent.StandingInstructions + `","default_instructions":"` + agent.StandingInstructions + `","title_instructions":` + startingTitleInstructions + `,"default_title_instructions":` + startingTitleInstructions + `,"home_question":"","new_chat_web":true,"new_chat_safety_check":true,"new_chat_commands":true,"new_chat_memory":true,"new_chat_internet":"limited","numbers":` + untouchedNumbers + `,"heading_model":"","suggested_heading":true,"heading_morning":"05:00","heading_afternoon":"12:00","heading_evening":"17:00","heading_night":"22:00","starting_times":{"heading_morning":"05:00","heading_afternoon":"12:00","heading_evening":"17:00","heading_night":"22:00"},"time_zone":""`

func TestSettingsStartWithNoDefaultModel(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	response := h.do(http.MethodGet, "/api/settings", "", cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"","classifier_model":"","classifier_strictness":"balanced","web_access":true,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, response.Body.String())
}

func TestTheDefaultModelCanBeSetAndReadBack(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	changed := h.do(http.MethodPut, "/api/settings", `{"default_model":"anthropic/test-model"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"anthropic/test-model","classifier_model":"","classifier_strictness":"balanced","web_access":true,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"anthropic/test-model","classifier_model":"","classifier_strictness":"balanced","web_access":true,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
}

func TestADefaultModelNeedsAProviderWithAKey(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	for _, model := range []string{"gemini/test-model", "mistral/test-model"} {
		response := h.do(http.MethodPut, "/api/settings", `{"default_model":"`+model+`"}`, cookie)
		require.Equal(t, http.StatusBadRequest, response.Code, model)
		assert.Equal(t, "provider_not_configured", readError(t, response).Error.Code, model)
	}
	assert.JSONEq(t, `{"settings":{"default_model":"","classifier_model":"","classifier_strictness":"balanced","web_access":true,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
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
	assert.JSONEq(t, `{"settings":{"default_model":"openai/test-model","classifier_model":"","classifier_strictness":"strict","web_access":false,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())

	changed = h.do(http.MethodPut, "/api/settings", `{"web_access":true}`, cookie)
	assert.JSONEq(t, `{"settings":{"default_model":"openai/test-model","classifier_model":"","classifier_strictness":"strict","web_access":true,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())
}

func TestABadClassifierSettingChangesNothing(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	for _, body := range []string{`{"web_access":false,"classifier_strictness":"none"}`, `{"web_access":false,"classifier_model":"small"}`, `{"web_access":"off"}`} {
		requireError(t, h.do(http.MethodPut, "/api/settings", body, cookie), http.StatusBadRequest, "invalid_request")
	}
	assert.JSONEq(t, `{"settings":{"default_model":"openai/test-model","classifier_model":"","classifier_strictness":"balanced","web_access":true,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String())
}

func TestNumbersAreKeptWithinTheirLimits(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	for _, numbers := range []string{`{"jobs_at_once":0}`, `{"jobs_at_once":11}`, `{"jobs_at_once":2.5}`, `{"pause_after":9}`, `{"pause_after":501}`, `{"note_length":99}`, `{"memory_size":2047}`, `{"memory_size":65537}`, `{"search_results":201}`, `{"session_hours":721}`, `{"wrong_passwords":2}`, `{"shortest_password":11}`, `{"default_model":5}`, `{}`} {
		requireError(t, h.do(http.MethodPut, "/api/settings", `{"numbers":`+numbers+`}`, cookie), http.StatusBadRequest, "invalid_request")
	}
	changed := h.do(http.MethodPut, "/api/settings", `{"numbers":{"jobs_at_once":10,"retries":0}}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Contains(t, changed.Body.String(), `"jobs_at_once":{"value":10,"start":3,`)
	assert.Contains(t, changed.Body.String(), `"retries":{"value":0,"start":3,`)
	assert.Contains(t, changed.Body.String(), `"pause_after":{"value":50,`)
}

func TestTheClassifierModelIsSetLikeTheDefaultModel(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	requireError(t, h.do(http.MethodPut, "/api/settings", `{"classifier_model":"small"}`, cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"classifier_model":"gemini/small"}`, cookie), http.StatusBadRequest, "provider_not_configured")
	changed := h.do(http.MethodPut, "/api/settings", `{"classifier_model":"openai/small"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.JSONEq(t, `{"settings":{"default_model":"","classifier_model":"openai/small","classifier_strictness":"balanced","web_access":true,"fold_steps":true,"classifier_relaxed_about":"","classifier_strict_about":"","check_commands":false,"title_model":"","automatic_summaries":true,"owner_name":""`+untouchedInstructions+`}}`, changed.Body.String())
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

func TestTheServiceAndItsAgentCanBeNamedAndTheNamesEmptied(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	for _, setting := range []string{"service_name", "agent_name"} {
		for given, kept := range map[string]string{" Aunt \n Marmalade ": "Aunt Marmalade", strings.Repeat("é", 30): strings.Repeat("é", 30), "  ": "", "": ""} {
			body, err := json.Marshal(map[string]string{setting: given})
			require.NoError(t, err)
			changed := h.do(http.MethodPut, "/api/settings", string(body), cookie)
			require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
			assert.Contains(t, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String(), `"`+setting+`":"`+kept+`"`)
		}
		requireError(t, h.do(http.MethodPut, "/api/settings", `{"`+setting+`":"`+strings.Repeat("é", 31)+`"}`, cookie), http.StatusBadRequest, "invalid_request")
	}
}

func TestTheSuggestedHeadingCanBeSetUpAndIsReadWithTheSettings(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	h.headings.heading = "Morning, Sam."

	changed := h.do(http.MethodPut, "/api/settings", `{"heading_model":"openai/small","suggested_heading":false,"heading_night":"23:30","numbers":{"heading_chats":5},"time_zone":"Europe/London"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Equal(t, 1, h.headings.woken)
	read := h.do(http.MethodGet, "/api/settings", "", cookie).Body.String()
	assert.Contains(t, read, `"heading_model":"openai/small","suggested_heading":false`)
	assert.Contains(t, read, `"heading_night":"23:30"`)
	assert.Contains(t, read, `"heading_chats":{"value":5,`)
	assert.Contains(t, read, `"time_zone":"Europe/London"`)
	assert.Contains(t, read, `"heading":"Morning, Sam."`)

	for _, bad := range []string{`{"heading_night":"25:00"}`, `{"heading_morning":""}`, `{"numbers":{"heading_chats":0}}`, `{"numbers":{"heading_chats":51}}`, `{"time_zone":"Mars/Base"}`, `{"time_zone":"Local"}`} {
		requireError(t, h.do(http.MethodPut, "/api/settings", bad, cookie), http.StatusBadRequest, "invalid_request")
	}
	requireError(t, h.do(http.MethodPut, "/api/settings", `{"heading_model":"mistral/small"}`, cookie), http.StatusBadRequest, "provider_not_configured")
}

func (h *harness) change(cookie *http.Cookie, settings string) {
	h.t.Helper()
	changed := h.do(http.MethodPut, "/api/settings", settings, cookie)
	require.Equal(h.t, http.StatusOK, changed.Code, changed.Body.String())
}

func TestNewChatsStartWithWhatTheOwnerChose(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	h.change(cookie, `{"new_chat_web":false,"new_chat_safety_check":false,"new_chat_memory":false}`)

	usual := decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", withMessage("one"), cookie)).Job
	chosen := decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", `{"message":"two","web":true}`, cookie)).Job

	assert.False(t, usual.Web || usual.SafetyCheck || usual.Memory)
	assert.True(t, usual.Commands)
	assert.True(t, chosen.Web)
	h.change(cookie, `{"new_chat_commands":false}`)
	assert.False(t, decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", withMessage("three"), cookie)).Job.Commands)
}

func TestAChatsInternetStartsOnTheChosenLevelAndOnlyTakesKnownOnes(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	start := func(body string) string {
		return decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", body, cookie)).Job.Internet
	}

	assert.Equal(t, "limited", start(withMessage("one")))
	h.change(cookie, `{"new_chat_internet":"offline"}`)
	assert.Equal(t, "offline", start(withMessage("two")))
	assert.Equal(t, "full", start(`{"message":"three","internet":"full"}`))

	requireError(t, h.do(http.MethodPut, "/api/settings", `{"new_chat_internet":"open"}`, cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodPost, "/api/jobs", `{"message":"four","internet":"open"}`, cookie), http.StatusBadRequest, "invalid_request")
}

func TestTheHomeQuestionAndTitleInstructionsGoBackToTheirStart(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	for _, body := range []string{`{"home_question":"` + strings.Repeat("é", 81) + `"}`, `{"title_instructions":" "}`, `{"title_instructions":"` + strings.Repeat("é", 1001) + `"}`} {
		requireError(t, h.do(http.MethodPut, "/api/settings", body, cookie), http.StatusBadRequest, "invalid_request")
	}

	changed := h.do(http.MethodPut, "/api/settings", `{"home_question":" What  next? ","title_instructions":"Two words."}`, cookie)
	assert.Contains(t, changed.Body.String(), `"title_instructions":"Two words."`)
	assert.Contains(t, changed.Body.String(), `"home_question":"What next?"`)

	changed = h.do(http.MethodPut, "/api/settings", `{"home_question":"","title_instructions":`+startingTitleInstructions+`}`, cookie)
	assert.Contains(t, changed.Body.String(), `"home_question":""`)
	_, kept, err := h.store.Setting(t.Context(), "title_instructions")
	require.NoError(t, err)
	assert.True(t, kept)
}

func TestTheSignInLimitsFollowTheSettings(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	h.change(cookie, `{"numbers":{"session_hours":720,"wrong_passwords":3,"password_wait_minutes":60,"shortest_password":64}}`)

	short := h.do(http.MethodPut, "/api/password", `{"current_password":"`+firstPassword+`","new_password":"`+strings.Repeat("a", 63)+`"}`, cookie)
	requireError(t, short, http.StatusBadRequest, "password_too_short")
	assert.Contains(t, short.Body.String(), "at least 64 characters")

	signedIn := h.do(http.MethodPost, "/api/session", `{"password":"`+firstPassword+`"}`, nil)
	require.Equal(t, http.StatusOK, signedIn.Code)
	assert.Equal(t, 720*60*60, signedIn.Result().Cookies()[0].MaxAge)

	for range 3 {
		requireError(t, h.do(http.MethodPost, "/api/session", `{"password":"wrong"}`, nil), http.StatusUnauthorized, "wrong_password")
	}
	blocked := h.do(http.MethodPost, "/api/session", `{"password":"`+firstPassword+`"}`, nil)
	assert.Equal(t, http.StatusTooManyRequests, blocked.Code)
	assert.Equal(t, "3600", blocked.Header().Get("Retry-After"))
}

func TestTheFileLimitsFollowTheSettings(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	h.change(cookie, `{"numbers":{"largest_file_mb":1,"files_per_message":1}}`)

	assert.Contains(t, h.do(http.MethodPost, "/api/uploads?name=a", strings.Repeat("x", 1_000_001), cookie).Body.String(), "up to 1 MB")
	assert.Contains(t, h.do(http.MethodPost, "/api/jobs", `{"message":"hi","files":["x","y"]}`, cookie).Body.String(), "at most 1 files")
}

func TestRepliesAreVisualOrText(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	changed := h.do(http.MethodPut, "/api/settings", `{"reply_style":"text"}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Contains(t, changed.Body.String(), `"reply_style":"text"`)

	refused := h.do(http.MethodPut, "/api/settings", `{"reply_style":"graphs"}`, cookie)
	assert.Equal(t, http.StatusBadRequest, refused.Code)
	assert.Contains(t, h.do(http.MethodGet, "/api/settings", "", cookie).Body.String(), `"reply_style":"text"`)
}
