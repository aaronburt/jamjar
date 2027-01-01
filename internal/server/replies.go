package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/aaronburt/jamjar/internal/store"
)

type replyJSON struct {
	MessageID int64  `json:"message_id"`
	Place     int    `json:"place"`
	Count     int    `json:"count"`
	StartedAt string `json:"started_at"`
}

func toReplyJSON(reply store.Reply) replyJSON {
	return replyJSON{MessageID: reply.MessageID, Place: reply.Place, Count: reply.Count, StartedAt: reply.StartedAt.UTC().Format(time.RFC3339)}
}

func (s *server) postRegenerate(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobOrRefusal(w, r)
	if !ok {
		return
	}
	job, err := s.store.RegenerateReply(r.Context(), job.ID, s.now())
	if s.writeChangedReplies(w, r, job, err) {
		s.jobs.Wake()
	}
}

func (s *server) putShownReply(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobOrRefusal(w, r)
	if !ok {
		return
	}
	var request struct {
		Place int `json:"place"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	messageID, err := strconv.ParseInt(r.PathValue("message"), 10, 64)
	if err != nil {
		s.writeChangedReplies(w, r, store.Job{}, store.ErrReplyMissing)
		return
	}
	job, err = s.store.ShowReply(r.Context(), job.ID, messageID, request.Place)
	s.writeChangedReplies(w, r, job, err)
}

func (s *server) writeChangedReplies(w http.ResponseWriter, r *http.Request, job store.Job, err error) bool {
	switch {
	case errors.Is(err, store.ErrJobBusy):
		s.writeError(w, r, http.StatusConflict, "job_busy", "This job is still working or waits for an answer.")
	case errors.Is(err, store.ErrJobMissing):
		s.writeJobNotFound(w, r)
	case errors.Is(err, store.ErrReplyMissing):
		s.writeError(w, r, http.StatusNotFound, "reply_not_found", "There is no such reply.")
	case err != nil:
		s.writeInternalError(w, r, err)
	default:
		s.live.RepliesChanged(job)
		s.live.JobChanged(r.Context(), job.ID)
		s.writeJSON(w, r, http.StatusOK, jobEnvelope{Job: toJobJSON(job)})
		return true
	}
	return false
}
