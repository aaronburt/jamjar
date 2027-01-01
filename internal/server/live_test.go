package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/auth"
	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	liveCheckInTests = 20 * time.Millisecond
	publicAddress    = "http://localhost:8080"
)

type liveBody struct {
	Type    string       `json:"type"`
	Job     *jobBody     `json:"job"`
	JobID   string       `json:"job_id"`
	Message *messageBody `json:"message"`
	Check   *checkBody   `json:"check"`
	Source  string       `json:"source"`
	Text    string       `json:"text"`
	Start   bool         `json:"start"`
	Heading *string      `json:"heading"`
}

func (h *harness) dialLive(cookie *http.Cookie, origin string) (*websocket.Conn, *http.Response, error) {
	h.t.Helper()
	listening := httptest.NewServer(h.handler)
	h.t.Cleanup(listening.Close)
	headers := http.Header{}
	if cookie != nil {
		headers.Set("Cookie", cookie.Name+"="+cookie.Value)
	}
	if origin != "" {
		headers.Set("Origin", origin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(listening.URL, "http")+"/api/live", &websocket.DialOptions{HTTPHeader: headers})
}

func (h *harness) watchLive(cookie *http.Cookie) *websocket.Conn {
	h.t.Helper()
	conn, _, err := h.dialLive(cookie, publicAddress)
	require.NoError(h.t, err)
	h.t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

func readLive(t *testing.T, conn *websocket.Conn) liveBody {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	kind, sent, err := conn.Read(ctx)
	require.NoError(t, err)
	require.Equal(t, websocket.MessageText, kind)
	var body liveBody
	decoder := json.NewDecoder(strings.NewReader(string(sent)))
	decoder.DisallowUnknownFields()
	require.NoError(t, decoder.Decode(&body), string(sent))
	return body
}

func readClose(t *testing.T, conn *websocket.Conn) websocket.CloseError {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, _, err := conn.Read(ctx)
		if err == nil {
			continue
		}
		var closed websocket.CloseError
		require.ErrorAs(t, err, &closed)
		return closed
	}
}

func refusal(t *testing.T, response *http.Response, err error) (int, string) {
	t.Helper()
	require.Error(t, err)
	require.NotNil(t, response)
	var body errorBody
	require.NoError(t, json.NewDecoder(response.Body).Decode(&body))
	return response.StatusCode, body.Error.Code
}

func TestTheLiveChannelNeedsASession(t *testing.T) {
	h := newHarness(t, publicAddress)
	h.setFirstPassword()

	_, response, err := h.dialLive(nil, publicAddress)
	status, code := refusal(t, response, err)

	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "not_signed_in", code)
}

func TestTheLiveChannelRefusesAPageFromAnotherWebsite(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.setFirstPassword()

	for _, origin := range []string{"http://evil.example", "https://localhost:8080", "http://localhost:9090"} {
		_, response, err := h.dialLive(cookie, origin)
		status, code := refusal(t, response, err)

		assert.Equal(t, http.StatusForbidden, status, origin)
		assert.Equal(t, "cross_site_request", code, origin)
	}
}

func TestTheLiveChannelSendsJobsMessagesAndLiveTextInTheApprovedShape(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	conn := h.watchLive(cookie)

	started := h.startJob(cookie, "Tidy the notes")
	assert.Equal(t, liveBody{Type: "job", Job: &started}, readLive(t, conn))
	first := readLive(t, conn)
	assert.Equal(t, "message", first.Type)
	assert.Equal(t, started.ID, first.JobID)
	assert.Equal(t, "owner", first.Message.Role)
	assert.Equal(t, "Tidy the notes", first.Message.Text)
	assert.Equal(t, liveBody{Type: "message", JobID: started.ID, Message: first.Message}, first)

	run := h.live.Follow(h.stored(started))
	run.Begin(live.SourceReply)
	run.Write("Let me ")
	run.Write("look.")
	run.Begin(live.SourceCommand)
	run.Write("a.txt\n")
	assert.Equal(t, liveBody{Type: "live", JobID: started.ID, Source: "reply", Text: "Let me ", Start: true}, readLive(t, conn))
	assert.Equal(t, liveBody{Type: "live", JobID: started.ID, Source: "reply", Text: "look."}, readLive(t, conn))
	assert.Equal(t, liveBody{Type: "live", JobID: started.ID, Source: "command", Text: "a.txt\n", Start: true}, readLive(t, conn))

	tokens := 7
	saved := store.Message{ID: 9, JobID: h.stored(started).ID, JobPublicID: started.ID, Role: store.RoleAgent, Text: "Done.", Content: `{"tool_calls":[]}`, InputTokens: &tokens, OutputTokens: &tokens, CreatedAt: h.now}
	h.live.MessageSaved(saved)
	assert.Equal(t, liveBody{Type: "message", JobID: started.ID, Message: &messageBody{
		ID: 9, Role: "agent", Text: "Done.", InputTokens: &tokens, OutputTokens: &tokens, CreatedAt: "2027-01-01T12:00:00Z",
	}}, readLive(t, conn))
}

func TestAReplyAndAStopAreAnnouncedOnTheLiveChannel(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.signedInWithAModel()
	started := h.startJob(cookie, "Tidy the notes")
	require.NoError(t, h.store.SetJobStatus(context.Background(), h.stored(started).ID, store.StatusWaiting, h.now))
	conn := h.watchLive(cookie)

	response := h.do(http.MethodPost, "/api/jobs/"+started.ID+"/messages", withMessage("And the drafts"), cookie)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	added := decode[jobResponse](t, response)
	assert.Equal(t, liveBody{Type: "message", JobID: started.ID, Message: added.Message}, readLive(t, conn))
	assert.Equal(t, liveBody{Type: "job", Job: &added.Job}, readLive(t, conn))
	assert.Equal(t, "queued", added.Job.Status)

	response = h.do(http.MethodPost, "/api/jobs/"+started.ID+"/stop", "", cookie)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	stopped := decode[jobResponse](t, response).Job
	assert.Equal(t, liveBody{Type: "job", Job: &stopped}, readLive(t, conn))
}

func TestAPageThatConnectsMidReplyGetsTheTextSoFar(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.setFirstPassword()
	run := h.live.Follow(store.Job{ID: 4, PublicID: "four"})
	run.Begin(live.SourceReply)
	run.Write("Let me ")
	run.Write("look.")

	conn := h.watchLive(cookie)

	assert.Equal(t, liveBody{Type: "live", JobID: "four", Source: "reply", Text: "Let me look.", Start: true}, readLive(t, conn))
}

func TestTheLiveChannelClosesWhenItsSessionEnds(t *testing.T) {
	for name, end := range map[string]func(h *harness, cookie *http.Cookie){
		"signed out": func(h *harness, cookie *http.Cookie) {
			idHash, ok := auth.SessionIDHash(cookie.Value)
			require.True(h.t, ok)
			require.NoError(h.t, h.store.DeleteSession(context.Background(), idHash))
		},
		"24 hours passed": func(h *harness, _ *http.Cookie) {
			h.clock.Lock()
			defer h.clock.Unlock()
			h.now = h.now.Add(24 * time.Hour)
		},
	} {
		h := newHarness(t, publicAddress)
		cookie := h.setFirstPassword()
		conn := h.watchLive(cookie)

		end(h, cookie)

		closed := readClose(t, conn)
		assert.Equal(t, websocket.StatusPolicyViolation, closed.Code, name)
		assert.Equal(t, "not_signed_in", closed.Reason, name)
	}
}

func TestTheLiveChannelStaysOpenWhileItsSessionHolds(t *testing.T) {
	h := newHarness(t, publicAddress)
	cookie := h.setFirstPassword()
	conn := h.watchLive(cookie)

	time.Sleep(5 * liveCheckInTests)
	h.live.MessageSaved(store.Message{ID: 2, JobID: 1, Role: store.RoleOwner, Text: "Still here", CreatedAt: h.now})

	assert.Equal(t, "Still here", readLive(t, conn).Message.Text)
}

func TestTheLiveChannelOnlySendsAndClosesOnAPageThatWrites(t *testing.T) {
	h := newHarness(t, publicAddress)
	conn := h.watchLive(h.setFirstPassword())

	require.NoError(t, conn.Write(context.Background(), websocket.MessageText, []byte(`{"type":"stop"}`)))

	assert.Equal(t, websocket.StatusPolicyViolation, readClose(t, conn).Code)
}

func TestAPageCutOffByTheCoreIsToldToConnectAgain(t *testing.T) {
	h := newHarness(t, publicAddress)
	conn := h.watchLive(h.setFirstPassword())

	h.live.Close()

	closed := readClose(t, conn)
	assert.Equal(t, websocket.StatusTryAgainLater, closed.Code)
	assert.Equal(t, "connect_again", closed.Reason)
}

func TestOpenPagesHearANewHeadingAndThatItIsGone(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	page := h.watchLive(h.setFirstPassword())

	h.live.HeadingChanged("Morning, Sam.")
	h.live.HeadingChanged("")

	for _, heading := range []string{"Morning, Sam.", ""} {
		heard := readLive(t, page)
		assert.Equal(t, "heading", heard.Type)
		require.NotNil(t, heard.Heading)
		assert.Equal(t, heading, *heard.Heading)
	}
}
