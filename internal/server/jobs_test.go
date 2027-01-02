package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/store"
)

type jobBody struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	StatusNote  string   `json:"status_note"`
	Model       string   `json:"model"`
	Thinking    string   `json:"thinking"`
	SafetyCheck bool     `json:"safety_check"`
	Web         bool     `json:"web"`
	Commands    bool     `json:"commands"`
	Internet    string   `json:"internet"`
	OpenedSites []string `json:"opened_sites"`
	Memory      bool     `json:"memory"`
	Jam         string   `json:"jam"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type stepBody struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Command     string `json:"command"`
}

type messageBody struct {
	ID           int64      `json:"id"`
	Role         string     `json:"role"`
	Text         string     `json:"text"`
	Thinking     string     `json:"thinking"`
	InputTokens  *int       `json:"input_tokens"`
	OutputTokens *int       `json:"output_tokens"`
	Steps        []stepBody `json:"steps"`
	StepID       string     `json:"step_id"`
	Failed       *bool      `json:"failed"`
	Files        []fileBody `json:"files"`
	CreatedAt    string     `json:"created_at"`
}

type fileBody struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Added bool   `json:"added"`
}

type jobResponse struct {
	Job      jobBody       `json:"job"`
	Message  *messageBody  `json:"message"`
	Messages []messageBody `json:"messages"`
	Checks   []checkBody   `json:"checks"`
	Replies  []replyBody   `json:"replies"`
}

type jobListResponse struct {
	More     bool      `json:"more"`
	Jobs     []jobBody `json:"jobs"`
	NeedsYou []jobBody `json:"needs_you"`
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	decoder := json.NewDecoder(response.Body)
	decoder.DisallowUnknownFields()
	require.NoError(t, decoder.Decode(&body))
	return body
}

func withMessage(text string) string {
	encoded, _ := json.Marshal(map[string]string{"message": text})
	return string(encoded)
}

func (h *harness) setDefaultModel(cookie *http.Cookie, model string) {
	h.t.Helper()
	response := h.do(http.MethodPut, "/api/settings", `{"default_model":"`+model+`"}`, cookie)
	require.Equal(h.t, http.StatusOK, response.Code, response.Body.String())
}

func (h *harness) signedInWithAModel() *http.Cookie {
	h.t.Helper()
	cookie := h.setFirstPassword()
	h.setDefaultModel(cookie, "openai/test-model")
	return cookie
}

func (h *harness) startJob(cookie *http.Cookie, text string) jobBody {
	h.t.Helper()
	response := h.do(http.MethodPost, "/api/jobs", withMessage(text), cookie)
	require.Equal(h.t, http.StatusCreated, response.Code, response.Body.String())
	return decode[jobResponse](h.t, response).Job
}

func (h *harness) stored(job jobBody) store.Job {
	h.t.Helper()
	found, ok, err := h.store.FindJobByPublicID(context.Background(), job.ID)
	require.NoError(h.t, err)
	require.True(h.t, ok)
	return found
}

func TestStartingAJobAnswersItQueuedWithATitleFromItsFirstLine(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	job := h.startJob(cookie, "  Sort the photos\nby year, newest first")

	assert.Equal(t, jobBody{ID: job.ID, Title: "Sort the photos", Status: "queued", SafetyCheck: true, Web: true, Commands: true, Memory: true, Internet: "limited", OpenedSites: []string{}, Model: "openai/test-model", Jam: "raspberry", CreatedAt: "2027-01-01T12:00:00Z", UpdatedAt: "2027-01-01T12:00:00Z"}, job)
	assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, job.ID)
}

func TestAJobTitleIsCutAtEightyCharacters(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	job := h.startJob(cookie, strings.Repeat("é", 81))

	assert.Equal(t, strings.Repeat("é", 80), job.Title)
}

func TestReadingAJobGivesItsMessagesInOrder(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")
	h.now = h.now.Add(time.Minute)
	added := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/messages", withMessage("Skip the screenshots"), cookie)
	require.Equal(t, http.StatusCreated, added.Code, added.Body.String())

	response := h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	body := decode[jobResponse](t, response)
	assert.Equal(t, job.ID, body.Job.ID)
	assert.Equal(t, "2027-01-01T12:01:00Z", body.Job.UpdatedAt)
	assert.Equal(t, []messageBody{
		{ID: 1, Role: "owner", Text: "Sort the photos", CreatedAt: "2027-01-01T12:00:00Z"},
		{ID: 2, Role: "owner", Text: "Skip the screenshots", CreatedAt: "2027-01-01T12:01:00Z"},
	}, body.Messages)
	addedBody := decode[jobResponse](t, added)
	assert.Equal(t, messageBody{ID: 2, Role: "owner", Text: "Skip the screenshots", CreatedAt: "2027-01-01T12:01:00Z"}, *addedBody.Message)
	assert.Equal(t, "queued", addedBody.Job.Status)
}

func TestListingJobsIsNewestFirstFiftyAtATime(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	for number := range 52 {
		_, _, err := h.store.CreateJob(context.Background(), store.NewJob{Title: fmt.Sprintf("job %d", number+1), Model: "openai/test-model", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: "text"}}, h.now)
		require.NoError(t, err)
	}

	firstPage := decode[jobListResponse](t, h.do(http.MethodGet, "/api/jobs", "", cookie))
	secondPage := decode[jobListResponse](t, h.do(http.MethodGet, "/api/jobs?before="+firstPage.Jobs[49].UpdatedAt+","+firstPage.Jobs[49].ID, "", cookie))

	require.Len(t, firstPage.Jobs, 50)
	assert.True(t, firstPage.More)
	assert.Equal(t, "job 52", firstPage.Jobs[0].Title)
	assert.Equal(t, "job 3", firstPage.Jobs[49].Title)
	require.Len(t, secondPage.Jobs, 2)
	assert.False(t, secondPage.More)
	assert.Equal(t, "job 2", secondPage.Jobs[0].Title)
	assert.Equal(t, "job 1", secondPage.Jobs[1].Title)
}

func TestTheFirstPageAlsoListsEveryJobThatNeedsTheOwner(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	ctx := context.Background()
	for number := range 51 {
		_, _, err := h.store.CreateJob(ctx, store.NewJob{Title: fmt.Sprintf("job %d", number+1), Model: "openai/test-model", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: "text"}}, h.now)
		require.NoError(t, err)
	}
	require.NoError(t, h.store.SetJobStatus(ctx, 1, store.StatusFailed, h.now))

	firstPage := decode[jobListResponse](t, h.do(http.MethodGet, "/api/jobs", "", cookie))
	secondPage := decode[jobListResponse](t, h.do(http.MethodGet, "/api/jobs?before="+firstPage.Jobs[49].UpdatedAt+","+firstPage.Jobs[49].ID, "", cookie))

	require.Len(t, firstPage.Jobs, 50)
	assert.Equal(t, "job 2", firstPage.Jobs[49].Title)
	require.Len(t, firstPage.NeedsYou, 1)
	assert.Equal(t, "job 1", firstPage.NeedsYou[0].Title)
	assert.Empty(t, secondPage.NeedsYou)
}

func TestListingJobsOnAFreshInstallGivesAnEmptyList(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	response := h.do(http.MethodGet, "/api/jobs", "", cookie)

	assert.JSONEq(t, `{"jobs":[],"more":false}`, response.Body.String())
}

func TestAddingAMessageToAnEndedJobQueuesItAgain(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")
	require.NoError(t, h.store.SetJobStatus(context.Background(), h.stored(job).ID, store.StatusDone, h.now))

	response := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/messages", withMessage("One more thing"), cookie)

	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	assert.Equal(t, "queued", decode[jobResponse](t, response).Job.Status)
}

func TestStoppingAJobSetsItStoppedAndAnEndedJobCannotBeStopped(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")

	first := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/stop", "", cookie)
	second := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/stop", "", cookie)

	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	assert.Equal(t, "stopped", decode[jobResponse](t, first).Job.Status)
	requireError(t, second, http.StatusConflict, "job_already_ended")
}

func TestAStoppedJobCanBeMarkedDoneOnce(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")
	h.do(http.MethodPost, "/api/jobs/"+job.ID+"/stop", "", cookie)

	first := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/done", "", cookie)
	second := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/done", "", cookie)

	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	assert.Equal(t, "done", decode[jobResponse](t, first).Job.Status)
	requireError(t, second, http.StatusConflict, "job_already_ended")
}

func TestAQuestionIsShownAsAMessageAndADroppedStepAsSkipped(t *testing.T) {
	asking, err := toMessageJSON(store.Message{Role: store.RoleAgent, Text: "Which one?", Content: `{"text":"","tool_calls":[{"id":"q","name":"ask_owner","arguments":{"question":"Which one?"}},{"id":"c","name":"run_command","arguments":{"command":"ls"}}]}`})
	require.NoError(t, err)
	require.Len(t, asking.Steps, 1)
	assert.Equal(t, "c", asking.Steps[0].ID)

	asked, err := toMessageJSON(store.Message{Role: store.RoleTool, Content: `{"tool_call_id":"q","name":"ask_owner","output":"","is_error":false}`})
	require.NoError(t, err)
	assert.Empty(t, asked.StepID)

	dropped, err := toMessageJSON(store.Message{Role: store.RoleTool, Content: `{"tool_call_id":"c","name":"run_command","output":"","is_error":true,"skipped":true}`})
	require.NoError(t, err)
	assert.True(t, dropped.Skipped)
}

func TestAnUnknownJobIsNotFound(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	h.startJob(cookie, "Sort the photos")

	for _, request := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/jobs/019b7a2e-6c00-7000-8000-000000000007", ""},
		{http.MethodGet, "/api/jobs/1", ""},
		{http.MethodGet, "/api/jobs/seven", ""},
		{http.MethodGet, "/api/jobs/0", ""},
		{http.MethodPost, "/api/jobs/7/messages", withMessage("hello")},
		{http.MethodPost, "/api/jobs/7/stop", ""},
		{http.MethodPost, "/api/jobs/7/done", ""},
		{http.MethodDelete, "/api/jobs/7", ""},
	} {
		response := h.do(request.method, request.path, request.body, cookie)
		require.Equal(t, http.StatusNotFound, response.Code, request.path)
		assert.Equal(t, "job_not_found", readError(t, response).Error.Code, request.path)
	}
}

func TestAnEmptyMessageOrABadPageMarkIsRefused(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")

	requireError(t, h.do(http.MethodPost, "/api/jobs", withMessage(" \n\t"), cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodPost, "/api/jobs/"+job.ID+"/messages", withMessage(""), cookie), http.StatusBadRequest, "invalid_request")
	for _, mark := range []string{"soon", job.ID, job.UpdatedAt, "soon," + job.ID, job.UpdatedAt + ",soon"} {
		requireError(t, h.do(http.MethodGet, "/api/jobs?before="+mark, "", cookie), http.StatusBadRequest, "invalid_request")
	}
}

func TestEveryJobAddressNeedsASession(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")

	for _, request := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/jobs", withMessage("hello")},
		{http.MethodGet, "/api/jobs", ""},
		{http.MethodGet, "/api/jobs/" + job.ID, ""},
		{http.MethodPost, "/api/jobs/" + job.ID + "/messages", withMessage("hello")},
		{http.MethodPost, "/api/jobs/" + job.ID + "/stop", ""},
		{http.MethodPost, "/api/jobs/" + job.ID + "/done", ""},
		{http.MethodDelete, "/api/jobs/" + job.ID, ""},
	} {
		response := h.do(request.method, request.path, request.body, nil)
		require.Equal(t, http.StatusUnauthorized, response.Code, request.path)
		assert.Equal(t, "not_signed_in", readError(t, response).Error.Code, request.path)
	}
	assert.Equal(t, store.StatusQueued, h.stored(job).Status)
}

func TestStartingAJobIsRefusedUntilADefaultModelIsSet(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	response := h.do(http.MethodPost, "/api/jobs", withMessage("Sort the photos"), cookie)

	requireError(t, response, http.StatusConflict, "no_default_model")
	assert.JSONEq(t, `{"jobs":[],"more":false}`, h.do(http.MethodGet, "/api/jobs", "", cookie).Body.String())
}

func TestAJobKeepsTheModelItStartedWithWhenTheDefaultChanges(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")

	h.setDefaultModel(cookie, "anthropic/other-model")
	second := h.startJob(cookie, "Name the files")

	first := decode[jobResponse](t, h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie)).Job
	assert.Equal(t, "openai/test-model", first.Model)
	assert.Equal(t, "anthropic/other-model", second.Model)
}

func TestStartingAJobOrAddingAMessageWakesTheAgentLoop(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	job := h.startJob(cookie, "Sort the photos")

	assert.Equal(t, 1, h.jobs.woken())

	response := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/messages", withMessage("by year"), cookie)

	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	assert.Equal(t, 2, h.jobs.woken())
	assert.Empty(t, h.jobs.cancelledJobs())
}

func TestStoppingAJobCancelsItInTheAgentLoop(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")

	first := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/stop", "", cookie)
	second := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/stop", "", cookie)

	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	require.Equal(t, http.StatusConflict, second.Code, second.Body.String())
	assert.Equal(t, []int64{h.stored(job).ID}, h.jobs.cancelledJobs())
}

func TestAJobAnswersWithItsStatusNoteAndAgentMessagesWithTheirTokenCounts(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")
	ctx := context.Background()
	_, claimed, err := h.store.ClaimQueuedJob(ctx, h.now)
	require.NoError(t, err)
	require.True(t, claimed)
	_, err = h.store.AddAgentMessage(ctx, h.stored(job).ID, "Sorted.", `{"text":"Sorted.","tool_calls":[]}`, 120, 7, h.now)
	require.NoError(t, err)
	_, err = h.store.EndRun(ctx, h.stored(job).ID, store.StatusWaiting, "Paused after 50 model calls. Reply to continue.", 2, h.now)
	require.NoError(t, err)

	response := h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.NotContains(t, strings.SplitN(response.Body.String(), `"role":"agent"`, 2)[0], "input_tokens")
	body := decode[jobResponse](t, response)
	assert.Equal(t, "waiting", body.Job.Status)
	assert.Equal(t, "Paused after 50 model calls. Reply to continue.", body.Job.StatusNote)
	require.Len(t, body.Messages, 2)
	assert.Nil(t, body.Messages[0].InputTokens)
	assert.Nil(t, body.Messages[0].OutputTokens)
	require.NotNil(t, body.Messages[1].InputTokens)
	require.NotNil(t, body.Messages[1].OutputTokens)
	assert.Equal(t, 120, *body.Messages[1].InputTokens)
	assert.Equal(t, 7, *body.Messages[1].OutputTokens)
}

func TestAnAgentMessageListsItsStepsAndEachResultNamesItsStep(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")
	ctx := context.Background()
	_, claimed, err := h.store.ClaimQueuedJob(ctx, h.now)
	require.NoError(t, err)
	require.True(t, claimed)
	_, err = h.store.AddAgentMessage(ctx, h.stored(job).ID, "Looking.", `{"text":"Looking.","thinking":"The folder first.","tool_calls":[`+
		`{"id":"c1","name":"run_command","arguments":{"command":"ls photos","description":"List the photos"}},`+
		`{"id":"c2","name":"run_command","arguments":{"command":"rm x"}},`+
		`{"id":"c3","name":"run_command","arguments":{"command":5}}]}`, 1, 1, h.now)
	require.NoError(t, err)
	_, err = h.store.AddToolMessage(ctx, h.stored(job).ID, "a.jpg", `{"tool_call_id":"c1","name":"run_command","output":"a.jpg","is_error":false}`, h.now)
	require.NoError(t, err)
	_, err = h.store.AddToolMessage(ctx, h.stored(job).ID, "exit code 1", `{"tool_call_id":"c2","name":"run_command","output":"exit code 1","is_error":true}`, h.now)
	require.NoError(t, err)

	response := h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	messages := decode[jobResponse](t, response).Messages
	require.Len(t, messages, 4)
	assert.Equal(t, "The folder first.", messages[1].Thinking)
	assert.Nil(t, messages[0].Steps)
	assert.Nil(t, messages[0].Failed)
	assert.Equal(t, []stepBody{{ID: "c1", Description: "List the photos", Command: "ls photos"}, {ID: "c2", Command: "rm x"}, {ID: "c3"}}, messages[1].Steps)
	succeeded, failed := false, true
	assert.Equal(t, messageBody{ID: 3, Role: "tool", Text: "a.jpg", StepID: "c1", Failed: &succeeded, CreatedAt: "2027-01-01T12:00:00Z"}, messages[2])
	assert.Equal(t, messageBody{ID: 4, Role: "tool", Text: "exit code 1", StepID: "c2", Failed: &failed, CreatedAt: "2027-01-01T12:00:00Z"}, messages[3])
}

func TestAJobWhoseStoredMessageCannotBeReadAnswersAnInternalError(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Sort the photos")
	_, claimed, err := h.store.ClaimQueuedJob(context.Background(), h.now)
	require.NoError(t, err)
	require.True(t, claimed)
	_, err = h.store.AddAgentMessage(context.Background(), h.stored(job).ID, "Broken.", "not JSON", 1, 1, h.now)
	require.NoError(t, err)

	response := h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie)

	assert.Equal(t, http.StatusInternalServerError, response.Code)
}

func TestDeletingAWorkingChatStopsItTellsEveryPageAndKeepsItsNotes(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Find a train")
	id := h.stored(job).ID
	require.NoError(t, h.store.SetJobStatus(t.Context(), id, store.StatusRunning, h.now))
	note := h.suggest(job, store.NoteRequest{Action: store.NoteAdd, Text: "No early trains."})
	require.NoError(t, h.store.AnswerNoteRequest(t.Context(), note, true, h.now))
	conn := h.watchLive(cookie)

	response := h.do(http.MethodDelete, "/api/jobs/"+job.ID, "", cookie)

	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	assert.Equal(t, liveBody{Type: "deleted", JobID: job.ID}, readLive(t, conn))
	assert.Equal(t, liveBody{Type: "notes"}, readLive(t, conn))
	assert.Equal(t, []int64{id}, h.jobs.cancelledJobs())
	assert.Equal(t, []int64{id}, h.headings.deleted)
	requireError(t, h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie), http.StatusNotFound, "job_not_found")
	requireError(t, h.do(http.MethodDelete, "/api/jobs/"+job.ID, "", cookie), http.StatusNotFound, "job_not_found")
	assert.JSONEq(t, `{"jobs":[],"more":false}`, h.do(http.MethodGet, "/api/jobs", "", cookie).Body.String())
	notes := decode[memoryJSON](t, h.do(http.MethodGet, "/api/notes", "", cookie)).Notes
	assert.Equal(t, []noteJSON{{ID: 1, Text: "No early trains.", ChatDeleted: true, UpdatedAt: "2027-01-01T12:00:00Z"}}, notes)
}
