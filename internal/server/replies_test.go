package server

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/store"
)

type replyBody struct {
	MessageID int64  `json:"message_id"`
	Place     int    `json:"place"`
	Count     int    `json:"count"`
	StartedAt string `json:"started_at"`
}

func (h *harness) agentAnswers(job jobBody, text string) {
	h.t.Helper()
	ctx := context.Background()
	id := h.stored(job).ID
	require.NoError(h.t, h.store.SetJobStatus(ctx, id, store.StatusRunning, h.now))
	_, err := h.store.AddAgentMessage(ctx, id, text, `{"tool_calls":[]}`, 1, 1, h.now)
	require.NoError(h.t, err)
	require.NoError(h.t, h.store.SetJobStatus(ctx, id, store.StatusDone, h.now))
}

func (h *harness) read(cookie *http.Cookie, job jobBody) jobResponse {
	h.t.Helper()
	response := h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie)
	require.Equal(h.t, http.StatusOK, response.Code, response.Body.String())
	return decode[jobResponse](h.t, response)
}

func TestAReplyIsRegeneratedAndTheFirstOneCanBeShownAgain(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Name a jam")
	h.agentAnswers(job, "Plum.")
	assert.Empty(t, h.read(cookie, job).Replies)
	conn := h.watchLive(cookie)
	woken := h.jobs.woken()

	response := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/regenerate", "", cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	queued := decode[jobResponse](t, response).Job
	assert.Equal(t, "queued", queued.Status)
	assert.Equal(t, woken+1, h.jobs.woken())
	assert.Equal(t, liveBody{Type: "replies", JobID: job.ID}, readLive(t, conn))
	assert.Equal(t, liveBody{Type: "job", Job: &queued}, readLive(t, conn))
	h.agentAnswers(job, "Quince.")
	after := h.read(cookie, job)
	require.Len(t, after.Messages, 2)
	assert.Equal(t, "Quince.", after.Messages[1].Text)
	asked := after.Messages[0].ID
	assert.Equal(t, []replyBody{{MessageID: asked, Place: 2, Count: 2, StartedAt: "2027-01-01T12:00:00Z"}}, after.Replies)

	response = h.do(http.MethodPut, fmt.Sprintf("/api/jobs/%s/replies/%d", job.ID, asked), `{"place":1}`, cookie)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.Equal(t, liveBody{Type: "replies", JobID: job.ID}, readLive(t, conn))
	assert.Equal(t, "Plum.", h.read(cookie, job).Messages[1].Text)
	assert.Equal(t, woken+1, h.jobs.woken())
}

func TestRepliesOfABusyJobAndRepliesThatAreNotThereAreRefused(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	job := h.startJob(cookie, "Name a jam")
	address := "/api/jobs/" + job.ID

	requireError(t, h.do(http.MethodPost, address+"/regenerate", "", cookie), http.StatusConflict, "job_busy")
	requireError(t, h.do(http.MethodPut, address+"/replies/1", `{"place":1}`, cookie), http.StatusConflict, "job_busy")
	h.agentAnswers(job, "Plum.")
	requireError(t, h.do(http.MethodPut, address+"/replies/1", `{"place":1}`, cookie), http.StatusNotFound, "reply_not_found")
	requireError(t, h.do(http.MethodPut, address+"/replies/plum", `{"place":1}`, cookie), http.StatusNotFound, "reply_not_found")
}
