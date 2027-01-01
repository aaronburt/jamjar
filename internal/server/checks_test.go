package server

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/store"
)

type checkBody struct {
	ID        int64  `json:"id"`
	MessageID int64  `json:"message_id"`
	StepID    string `json:"step_id"`
	Tool      string `json:"tool"`
	Call      string `json:"call"`
	Reason    string `json:"reason"`
	Verdict   string `json:"verdict"`
	Note      string `json:"note"`
	Waiting   bool   `json:"waiting"`
	Answer    string `json:"answer"`
	CreatedAt string `json:"created_at"`
}

func (h *harness) waitingCheck(cookie *http.Cookie) store.Check {
	h.t.Helper()
	ctx := context.Background()
	job := h.startJob(cookie, "What is the weather?")
	_, _, err := h.store.ClaimQueuedJob(ctx, h.now)
	require.NoError(h.t, err)
	message, err := h.store.AddAgentMessage(ctx, h.stored(job).ID, "", `{"tool_calls":[{"id":"c1","name":"web_search","arguments":{"words":"cheap shoes","reason":"Find shoes"}}]}`, 1, 1, h.now)
	require.NoError(h.t, err)
	check, err := h.store.AddCheck(ctx, store.Check{
		JobID: h.stored(job).ID, MessageID: message.ID, CallID: "c1", Server: "web", Tool: "web_search",
		Arguments: `{"words":"cheap shoes"}`, Reason: "Find shoes", Verdict: store.VerdictRefused, Note: "Search for the weather.", Pending: true,
	}, h.now)
	require.NoError(h.t, err)
	require.NoError(h.t, h.store.SetJobStatus(ctx, h.stored(job).ID, store.StatusWaiting, h.now))
	return check
}

func TestAJobShowsItsWebCallsAndTheirVerdicts(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	check := h.waitingCheck(cookie)

	body := decode[jobResponse](t, h.do(http.MethodGet, "/api/jobs/"+check.JobPublicID, "", cookie))

	assert.Equal(t, []stepBody{{ID: "c1", Description: "Find shoes", Command: "web_search cheap shoes"}}, body.Messages[1].Steps)
	assert.Equal(t, []checkBody{{
		ID: 1, MessageID: 2, StepID: "c1", Tool: "web_search", Call: "cheap shoes", Reason: "Find shoes", Verdict: "refused", Note: "Search for the weather.", Waiting: true, CreatedAt: "2027-01-01T12:00:00Z",
	}}, body.Checks)
}

func TestAnsweringACallQueuesTheJobAndTellsEveryPage(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	check := h.waitingCheck(cookie)
	conn := h.watchLive(cookie)
	woken := h.jobs.woken()

	response := h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/checks/1", `{"answer":"allowed"}`, cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	job := decode[jobResponse](t, response).Job
	assert.Equal(t, "queued", job.Status)
	assert.Equal(t, woken+1, h.jobs.woken())
	assert.Equal(t, liveBody{Type: "check", JobID: job.ID, Check: &checkBody{
		ID: 1, MessageID: 2, StepID: "c1", Tool: "web_search", Call: "cheap shoes", Reason: "Find shoes", Verdict: "refused", Note: "Search for the weather.", Answer: "allowed", CreatedAt: "2027-01-01T12:00:00Z",
	}}, readLive(t, conn))
	assert.Equal(t, liveBody{Type: "job", Job: &job}, readLive(t, conn))
	requireError(t, h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/checks/1", `{"answer":"denied"}`, cookie), http.StatusConflict, "check_not_waiting")
}

func TestABadAnswerToACallIsRefused(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	check := h.waitingCheck(cookie)

	requireError(t, h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/checks/1", `{"answer":"always"}`, cookie), http.StatusBadRequest, "invalid_request")
	requireError(t, h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/checks/x", `{"answer":"allowed"}`, cookie), http.StatusNotFound, "job_not_found")
	requireError(t, h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/checks/9", `{"answer":"allowed"}`, cookie), http.StatusConflict, "check_not_waiting")
	requireError(t, h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/checks/1", `{"answer":"allowed"}`, nil), http.StatusUnauthorized, "not_signed_in")
	requireError(t, h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/checks/1", `{"answer":"allowed"}`, cookie, "Origin", "https://elsewhere.example", "Sec-Fetch-Site", "cross-site"), http.StatusForbidden, "cross_site_request")
}

func TestWritingToAWaitingJobDeniesItsCall(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	check := h.waitingCheck(cookie)

	response := h.do(http.MethodPost, "/api/jobs/"+check.JobPublicID+"/messages", withMessage("Never mind"), cookie)

	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	body := decode[jobResponse](t, h.do(http.MethodGet, "/api/jobs/"+check.JobPublicID, "", cookie))
	assert.Equal(t, "denied", body.Checks[0].Answer)
	assert.False(t, body.Checks[0].Waiting)
}
