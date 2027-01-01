package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/aaronburt/jamjar/internal/store"
)

type checkJSON struct {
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

func toCheckJSON(check store.Check) (checkJSON, error) {
	var arguments map[string]json.RawMessage
	if err := json.Unmarshal([]byte(check.Arguments), &arguments); err != nil {
		return checkJSON{}, fmt.Errorf("read the arguments of check %d: %w", check.ID, err)
	}
	return checkJSON{
		ID:        check.ID,
		MessageID: check.MessageID,
		StepID:    check.CallID,
		Tool:      check.Tool,
		Call:      inWords(arguments),
		Reason:    check.Reason,
		Verdict:   check.Verdict,
		Note:      check.Note,
		Waiting:   check.Pending,
		Answer:    check.Answer,
		CreatedAt: check.CreatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func (s *server) postCheckAnswer(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobOrRefusal(w, r)
	if !ok {
		return
	}
	checkID, err := strconv.ParseInt(r.PathValue("check"), 10, 64)
	if err != nil {
		s.writeJobNotFound(w, r)
		return
	}
	var request struct {
		Answer string `json:"answer"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	if request.Answer != store.AnswerAllowed && request.Answer != store.AnswerDenied {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "answer must be allowed or denied.")
		return
	}
	job, check, err := s.store.AnswerCheck(r.Context(), job.ID, checkID, request.Answer, s.now())
	if errors.Is(err, store.ErrCheckNotWaiting) {
		s.writeError(w, r, http.StatusConflict, "check_not_waiting", "This call is no longer waiting for an answer.")
		return
	}
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.live.CheckSaved(check)
	s.live.JobChanged(r.Context(), job.ID)
	s.jobs.Wake()
	s.writeJSON(w, r, http.StatusOK, jobEnvelope{Job: toJobJSON(job)})
}
