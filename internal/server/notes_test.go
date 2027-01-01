package server

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/store"
)

func (h *harness) suggest(job jobBody, request store.NoteRequest) int64 {
	h.t.Helper()
	require.NoError(h.t, h.store.SuggestNote(h.t.Context(), h.stored(job).ID, request, h.now))
	memory, err := h.store.Memory(h.t.Context())
	require.NoError(h.t, err)
	return memory.Waiting[len(memory.Waiting)-1].ID
}

func TestTheOwnerAddsChangesAndDeletesNotes(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	assert.JSONEq(t, `{"notes":[],"waiting":[],"used":0,"most":8192,"longest":500}`, h.do(http.MethodGet, "/api/notes", "", cookie).Body.String())

	added := h.do(http.MethodPost, "/api/notes", `{"text":"Prefers pounds."}`, cookie)
	require.Equal(t, http.StatusOK, added.Code, added.Body.String())
	assert.JSONEq(t, `{"notes":[{"id":1,"text":"Prefers pounds.","updated_at":"2027-01-01T12:00:00Z"}],"waiting":[],"used":15,"most":8192,"longest":500}`, added.Body.String())

	changed := h.do(http.MethodPut, "/api/notes/1", `{"text":"Prefers euros."}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.Equal(t, "Prefers euros.", decode[memoryJSON](t, changed).Notes[0].Text)

	requireError(t, h.do(http.MethodPost, "/api/notes", `{"text":"Prefers euros."}`, cookie), http.StatusConflict, "note_known")
	requireError(t, h.do(http.MethodPost, "/api/notes", `{"text":" "}`, cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodPost, "/api/notes", `{"text":"`+strings.Repeat("x", 501)+`"}`, cookie), http.StatusBadRequest, "invalid_request")

	deleted := h.do(http.MethodDelete, "/api/notes/1", "", cookie)
	require.Equal(t, http.StatusOK, deleted.Code, deleted.Body.String())
	assert.Empty(t, decode[memoryJSON](t, deleted).Notes)
	requireError(t, h.do(http.MethodDelete, "/api/notes/1", "", cookie), http.StatusNotFound, "note_not_found")
	requireError(t, h.do(http.MethodDelete, "/api/notes/one", "", cookie), http.StatusNotFound, "note_not_found")
}

func TestTheOwnerAnswersASuggestedNote(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Find a train")
	id := h.suggest(job, store.NoteRequest{Action: store.NoteAdd, Text: "No early trains."})
	address := "/api/note-requests/" + strconv.FormatInt(id, 10)

	waiting := decode[memoryJSON](t, h.do(http.MethodGet, "/api/notes", "", cookie)).Waiting
	assert.Equal(t, []noteRequestJSON{{ID: id, Action: "add", Text: "No early trains.", JobID: job.ID, JobTitle: "Find a train", CreatedAt: "2027-01-01T12:00:00Z"}}, waiting)

	requireError(t, h.do(http.MethodPost, address, `{"answer":"perhaps"}`, cookie), http.StatusBadRequest, "invalid_request")
	allowed := h.do(http.MethodPost, address, `{"answer":"allowed"}`, cookie)
	require.Equal(t, http.StatusOK, allowed.Code, allowed.Body.String())
	memory := decode[memoryJSON](t, allowed)
	assert.Empty(t, memory.Waiting)
	assert.Equal(t, "No early trains.", memory.Notes[0].Text)
	assert.Equal(t, job.ID, memory.Notes[0].JobID)
	requireError(t, h.do(http.MethodPost, address, `{"answer":"denied"}`, cookie), http.StatusNotFound, "note_not_found")
}

func TestAFullMemoryRefusesANote(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	for index := range 16 {
		require.NoError(t, h.store.AddNote(t.Context(), strings.Repeat(string(rune('a'+index)), store.NoteLength.Start), h.now))
	}

	requireError(t, h.do(http.MethodPost, "/api/notes", `{"text":"`+strings.Repeat("z", 400)+`"}`, cookie), http.StatusConflict, "memory_full")
}

func TestOpenPagesAreToldThatNotesChanged(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	page := h.watchLive(cookie)

	h.do(http.MethodPost, "/api/notes", `{"text":"Prefers pounds."}`, cookie)

	assert.Equal(t, "notes", readLive(t, page).Type)
}

func TestTheOwnersInstructionsReplaceTheDefaultUntilPutBack(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	read := func(body string) settingsJSON {
		response := h.do(http.MethodPut, "/api/settings", body, cookie)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		return decode[settingsEnvelope](t, response).Settings
	}

	changed := read(`{"instructions":"  Answer in French. "}`)
	assert.Equal(t, "Answer in French.", changed.Instructions)
	assert.Equal(t, agent.StandingInstructions, changed.DefaultInstructions)

	back := read(`{"instructions":"` + agent.StandingInstructions + `"}`)
	assert.Equal(t, agent.StandingInstructions, back.Instructions)
	stored, _, err := h.store.Setting(t.Context(), agent.InstructionsSetting)
	require.NoError(t, err)
	assert.Empty(t, stored)

	named := read(`{"service_name":"Marmalade"}`)
	assert.True(t, strings.HasPrefix(named.Instructions, "You are Marmalade, an agent"), named.Instructions)
	assert.Equal(t, named.Instructions, named.DefaultInstructions)
	read(`{"instructions":"` + named.DefaultInstructions + `"}`)
	stored, _, err = h.store.Setting(t.Context(), agent.InstructionsSetting)
	require.NoError(t, err)
	assert.Empty(t, stored)

	for _, refused := range []string{" ", strings.Repeat("x", agent.MaxInstructions+1)} {
		requireError(t, h.do(http.MethodPut, "/api/settings", `{"instructions":"`+refused+`"}`, cookie), http.StatusBadRequest, "invalid_request")
	}
}

func TestAChatsMemoryIsOnUntilSwitchedOff(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "one")
	assert.True(t, h.stored(job).Memory)

	changed := h.do(http.MethodPut, "/api/jobs/"+job.ID, `{"memory":false}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	assert.False(t, decode[jobEnvelope](t, changed).Job.Memory)
}

func TestASuggestedNoteIsShownAsAStep(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "one")
	_, _, err := h.store.ClaimQueuedJob(t.Context(), h.now)
	require.NoError(t, err)
	_, err = h.store.AddAgentMessage(t.Context(), h.stored(job).ID, "", `{"tool_calls":[{"id":"c1","name":"suggest_note","arguments":{"action":"add","text":"Likes tea."}}]}`, 1, 1, h.now)
	require.NoError(t, err)

	messages := decode[jobEnvelope](t, h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie)).Messages

	assert.Equal(t, []stepJSON{{ID: "c1", Description: "Suggested a note for memory", Command: "Likes tea.", Note: true}}, messages[1].Steps)
}

func TestSearchAnswersWithTheChatTheMessageAndItsWords(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Find a quiet dryer")

	type foundBody struct{ Results []foundJSON }
	results := decode[foundBody](t, h.do(http.MethodGet, "/api/search?q=DRYER", "", cookie)).Results
	require.Len(t, results, 1)
	assert.Equal(t, job.ID, results[0].Job.ID)
	assert.Equal(t, "Find a quiet dryer", results[0].Snippet)
	assert.NotZero(t, results[0].MessageID)
	assert.JSONEq(t, `{"results":[]}`, h.do(http.MethodGet, "/api/search?q=kettle", "", cookie).Body.String())
	requireError(t, h.do(http.MethodGet, "/api/search?q=+", "", cookie), http.StatusBadRequest, "invalid_request")
}
