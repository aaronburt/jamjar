package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	jobsPerPage    = 50
	maxTitleLength = 80
)

type jobJSON struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	StatusNote string `json:"status_note"`
	Model      string `json:"model"`
	Jam        string `json:"jam"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type stepJSON struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Command     string `json:"command"`
}

type messageJSON struct {
	ID           int64      `json:"id"`
	Role         string     `json:"role"`
	Text         string     `json:"text"`
	InputTokens  *int       `json:"input_tokens,omitempty"`
	OutputTokens *int       `json:"output_tokens,omitempty"`
	Steps        []stepJSON `json:"steps,omitempty"`
	StepID       string     `json:"step_id,omitempty"`
	Failed       *bool      `json:"failed,omitempty"`
	Skipped      bool       `json:"skipped,omitempty"`
	CreatedAt    string     `json:"created_at"`
}

type jobEnvelope struct {
	Job      jobJSON       `json:"job"`
	Message  *messageJSON  `json:"message,omitempty"`
	Messages []messageJSON `json:"messages,omitempty"`
	Checks   []checkJSON   `json:"checks,omitempty"`
}

type jobListEnvelope struct {
	Jobs []jobJSON `json:"jobs"`
	More bool      `json:"more"`
}

func toJobJSON(job store.Job) jobJSON {
	return jobJSON{
		ID:         job.ID,
		Title:      job.Title,
		Status:     job.Status,
		StatusNote: job.StatusNote,
		Model:      job.Model,
		Jam:        job.Jam,
		CreatedAt:  job.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:  job.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toMessageJSON(message store.Message) (messageJSON, error) {
	answer := messageJSON{
		ID:           message.ID,
		Role:         message.Role,
		Text:         message.Text,
		InputTokens:  message.InputTokens,
		OutputTokens: message.OutputTokens,
		CreatedAt:    message.CreatedAt.UTC().Format(time.RFC3339),
	}
	switch message.Role {
	case store.RoleAgent:
		var stored struct {
			ToolCalls []struct {
				ID        string                     `json:"id"`
				Name      string                     `json:"name"`
				Arguments map[string]json.RawMessage `json:"arguments"`
			} `json:"tool_calls"`
		}
		if err := json.Unmarshal([]byte(message.Content), &stored); err != nil {
			return messageJSON{}, fmt.Errorf("read stored agent message %d: %w", message.ID, err)
		}
		for _, call := range stored.ToolCalls {
			if call.Name == agent.AskOwner {
				continue
			}
			answer.Steps = append(answer.Steps, toStepJSON(call.ID, call.Name, call.Arguments))
		}
	case store.RoleTool:
		var stored struct {
			ToolCallID string `json:"tool_call_id"`
			Name       string `json:"name"`
			IsError    bool   `json:"is_error"`
			Skipped    bool   `json:"skipped"`
		}
		if err := json.Unmarshal([]byte(message.Content), &stored); err != nil {
			return messageJSON{}, fmt.Errorf("read stored tool message %d: %w", message.ID, err)
		}
		answer.Failed, answer.Skipped = &stored.IsError, stored.Skipped
		if stored.Name != agent.AskOwner {
			answer.StepID = stored.ToolCallID
		}
	}
	return answer, nil
}

func toStepJSON(id, tool string, arguments map[string]json.RawMessage) stepJSON {
	step := stepJSON{ID: id, Description: textOrNothing(arguments["description"]), Command: textOrNothing(arguments["command"])}
	if reason := textOrNothing(arguments[outside.ReasonArgument]); reason != "" && step.Command == "" {
		delete(arguments, outside.ReasonArgument)
		step.Description, step.Command = reason, tool+" "+inWords(arguments)
	}
	return step
}

func inWords(arguments map[string]json.RawMessage) string {
	words := make([]string, 0, len(arguments))
	for _, name := range slices.Sorted(maps.Keys(arguments)) {
		words = append(words, textOrNothing(arguments[name]))
	}
	return strings.Join(words, " ")
}

func textOrNothing(argument json.RawMessage) string {
	var text string
	if err := json.Unmarshal(argument, &text); err != nil {
		return ""
	}
	return text
}

func (s *server) postJob(w http.ResponseWriter, r *http.Request) {
	text, ok := s.readMessage(w, r)
	if !ok {
		return
	}
	model, set, err := s.store.Setting(r.Context(), defaultModelSetting)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !set {
		s.writeError(w, r, http.StatusConflict, "no_default_model", "Set a default model in the settings before starting a job.")
		return
	}
	job, first, err := s.store.CreateJob(r.Context(), titleFrom(text), model, text, s.now())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.live.JobChanged(r.Context(), job.ID)
	s.live.MessageSaved(first)
	s.jobs.Wake()
	s.writeJSON(w, r, http.StatusCreated, jobEnvelope{Job: toJobJSON(job)})
}

func (s *server) getJobs(w http.ResponseWriter, r *http.Request) {
	var beforeID int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 1 {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", "before must be a job's id.")
			return
		}
		beforeID = parsed
	}
	jobs, err := s.store.ListJobs(r.Context(), beforeID, jobsPerPage+1)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	more := len(jobs) > jobsPerPage
	if more {
		jobs = jobs[:jobsPerPage]
	}
	list := jobListEnvelope{Jobs: make([]jobJSON, 0, len(jobs)), More: more}
	for _, job := range jobs {
		list.Jobs = append(list.Jobs, toJobJSON(job))
	}
	s.writeJSON(w, r, http.StatusOK, list)
}

func (s *server) getJob(w http.ResponseWriter, r *http.Request) {
	id, ok := jobID(r)
	if !ok {
		s.writeJobNotFound(w, r)
		return
	}
	job, found, err := s.store.FindJob(r.Context(), id)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !found {
		s.writeJobNotFound(w, r)
		return
	}
	messages, err := s.store.JobMessages(r.Context(), id)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	checks, err := s.store.JobChecks(r.Context(), id)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	envelope := jobEnvelope{Job: toJobJSON(job), Messages: make([]messageJSON, 0, len(messages))}
	for _, check := range checks {
		answer, err := toCheckJSON(check)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		envelope.Checks = append(envelope.Checks, answer)
	}
	for _, message := range messages {
		answer, err := toMessageJSON(message)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		envelope.Messages = append(envelope.Messages, answer)
	}
	s.writeJSON(w, r, http.StatusOK, envelope)
}

func (s *server) postJobMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := jobID(r)
	if !ok {
		s.writeJobNotFound(w, r)
		return
	}
	text, ok := s.readMessage(w, r)
	if !ok {
		return
	}
	job, message, found, err := s.store.AddOwnerMessage(r.Context(), id, text, s.now())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !found {
		s.writeJobNotFound(w, r)
		return
	}
	s.live.MessageSaved(message)
	s.live.JobChanged(r.Context(), job.ID)
	s.jobs.Wake()
	added, err := toMessageJSON(message)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusCreated, jobEnvelope{Job: toJobJSON(job), Message: &added})
}

func (s *server) endJob(end func(ctx context.Context, jobID int64, at time.Time) (store.Job, store.EndOutcome, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := jobID(r)
		if !ok {
			s.writeJobNotFound(w, r)
			return
		}
		job, outcome, err := end(r.Context(), id, s.now())
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		switch outcome {
		case store.JobMissing:
			s.writeJobNotFound(w, r)
		case store.AlreadyEnded:
			s.writeError(w, r, http.StatusConflict, "job_already_ended", "This job has already ended.")
		default:
			s.jobs.Cancel(job.ID)
			s.live.JobChanged(r.Context(), job.ID)
			s.writeJSON(w, r, http.StatusOK, jobEnvelope{Job: toJobJSON(job)})
		}
	}
}

func (s *server) readMessage(w http.ResponseWriter, r *http.Request) (string, bool) {
	var request struct {
		Message string `json:"message"`
	}
	if !s.readJSON(w, r, &request) {
		return "", false
	}
	if strings.TrimSpace(request.Message) == "" {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "The message is empty.")
		return "", false
	}
	return request.Message, true
}

func (s *server) writeJobNotFound(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, http.StatusNotFound, "job_not_found", "There is no job with this id.")
}

func jobID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func titleFrom(message string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	title := []rune(strings.TrimSpace(firstLine))
	if len(title) > maxTitleLength {
		title = title[:maxTitleLength]
	}
	return string(title)
}
