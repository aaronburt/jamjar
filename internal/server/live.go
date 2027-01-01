package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/aaronburt/jamjar/internal/live"
)

const (
	liveCheckEvery   = 30 * time.Second
	liveWriteTimeout = 10 * time.Second

	liveTypeJob     = "job"
	liveTypeMessage = "message"
	liveTypeCheck   = "check"
	liveTypeText    = "live"
	liveTypeHeading = "heading"
	liveTypeNotes   = "notes"
	liveTypeDeleted = "deleted"
	liveTypeReplies = "replies"

	closedNotSignedIn   = "not_signed_in"
	closedConnectAgain  = "connect_again"
	closedInternalError = "internal_error"
)

var errCutOff = errors.New("cut off by the live hub")

type liveJSON struct {
	Type    string       `json:"type"`
	Job     *jobJSON     `json:"job,omitempty"`
	JobID   string       `json:"job_id,omitempty"`
	Message *messageJSON `json:"message,omitempty"`
	Check   *checkJSON   `json:"check,omitempty"`
	Source  string       `json:"source,omitempty"`
	Text    string       `json:"text,omitempty"`
	Start   bool         `json:"start,omitempty"`
	Heading *string      `json:"heading,omitempty"`
}

func toLiveJSON(event live.Event) (liveJSON, error) {
	switch {
	case event.Job != nil:
		job := toJobJSON(*event.Job)
		return liveJSON{Type: liveTypeJob, Job: &job}, nil
	case event.Message != nil:
		message, err := toMessageJSON(*event.Message)
		return liveJSON{Type: liveTypeMessage, JobID: event.Message.JobPublicID, Message: &message}, err
	case event.Check != nil:
		check, err := toCheckJSON(*event.Check)
		return liveJSON{Type: liveTypeCheck, JobID: event.Check.JobPublicID, Check: &check}, err
	case event.Replies != "":
		return liveJSON{Type: liveTypeReplies, JobID: event.Replies}, nil
	case event.Deleted != "":
		return liveJSON{Type: liveTypeDeleted, JobID: event.Deleted}, nil
	case event.Notes:
		return liveJSON{Type: liveTypeNotes}, nil
	case event.Heading != nil:
		return liveJSON{Type: liveTypeHeading, Heading: event.Heading}, nil
	default:
		return liveJSON{Type: liveTypeText, JobID: event.Text.JobPublicID, Source: event.Text.Source, Text: event.Text.Text, Start: event.Text.Start}, nil
	}
}

func (s *server) getLive(w http.ResponseWriter, r *http.Request) {
	if err := s.checkBrowserOrigin(r); err != nil {
		s.refuseOtherWebsite(w, r, err)
		return
	}
	session, signedIn := s.sessionOrRefusal(w, r)
	if !signedIn {
		return
	}
	cutOff, cut := context.WithCancel(context.Background())
	defer cut()
	page := s.live.Join(cut)
	defer s.live.Leave(page)
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{s.publicHost}})
	if err != nil {
		s.logger.WarnContext(r.Context(), "live channel handshake failed", "error", err)
		return
	}
	defer func() { _ = conn.CloseNow() }()

	ctx, cancel := context.WithCancelCause(conn.CloseRead(r.Context()))
	defer cancel(nil)
	defer context.AfterFunc(cutOff, func() { cancel(errCutOff) })()
	check := time.NewTicker(s.liveCheck)
	defer check.Stop()

	for {
		select {
		case <-ctx.Done():
			if errors.Is(context.Cause(ctx), errCutOff) {
				s.closeLive(r, conn, websocket.StatusTryAgainLater, closedConnectAgain)
			}
			return
		case event := <-page.Events:
			answer, err := toLiveJSON(event)
			if err != nil {
				s.logger.ErrorContext(ctx, "live channel could not read a saved message", "error", err)
				s.closeLive(r, conn, websocket.StatusInternalError, closedInternalError)
				return
			}
			if !s.withinWriteTimeout(ctx, func(ctx context.Context) error { return wsjson.Write(ctx, conn, answer) }) {
				return
			}
		case <-check.C:
			_, holds, err := s.findSession(ctx, session.IDHash)
			if err != nil && ctx.Err() == nil {
				s.logger.ErrorContext(ctx, "live channel could not check its session", "error", err)
				s.closeLive(r, conn, websocket.StatusInternalError, closedInternalError)
				return
			}
			if !holds {
				s.closeLive(r, conn, websocket.StatusPolicyViolation, closedNotSignedIn)
				return
			}
			if !s.withinWriteTimeout(ctx, conn.Ping) {
				return
			}
		}
	}
}

func (s *server) withinWriteTimeout(ctx context.Context, send func(ctx context.Context) error) bool {
	ctx, cancel := context.WithTimeout(ctx, liveWriteTimeout)
	defer cancel()
	return send(ctx) == nil
}

func (s *server) closeLive(r *http.Request, conn *websocket.Conn, code websocket.StatusCode, reason string) {
	if err := conn.Close(code, reason); err != nil {
		s.logger.DebugContext(r.Context(), "live channel closed before its closing message", "error", err)
	}
}
