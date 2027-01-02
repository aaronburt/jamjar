package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
	"github.com/aaronburt/jamjar/internal/titles"
	"github.com/aaronburt/jamjar/internal/uploads"
)

const (
	jobsPerPage = 50
)

type jobJSON struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	StatusNote  string   `json:"status_note"`
	Model       string   `json:"model"`
	Thinking    string   `json:"thinking"`
	SafetyCheck bool     `json:"safety_check"`
	Web         bool     `json:"web"`
	Commands    bool     `json:"commands"`
	Memory      bool     `json:"memory"`
	Internet    string   `json:"internet"`
	OpenedSites []string `json:"opened_sites"`
	Jam         string   `json:"jam"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type stepJSON struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Command     string `json:"command"`
	Note        bool   `json:"note,omitempty"`
}

type messageJSON struct {
	ID           int64      `json:"id"`
	Role         string     `json:"role"`
	Text         string     `json:"text"`
	Thinking     string     `json:"thinking,omitempty"`
	InputTokens  *int       `json:"input_tokens,omitempty"`
	OutputTokens *int       `json:"output_tokens,omitempty"`
	Steps        []stepJSON `json:"steps,omitempty"`
	StepID       string     `json:"step_id,omitempty"`
	Failed       *bool      `json:"failed,omitempty"`
	Skipped      bool       `json:"skipped,omitempty"`
	Files        []fileJSON `json:"files,omitempty"`
	CreatedAt    string     `json:"created_at"`
}

type messageRequest struct {
	Message string   `json:"message"`
	Files   []string `json:"files"`
}

type jobChangeRequest struct {
	Model       *string `json:"model"`
	Thinking    *string `json:"thinking"`
	SafetyCheck *bool   `json:"safety_check"`
	Web         *bool   `json:"web"`
	Commands    *bool   `json:"commands"`
	Memory      *bool   `json:"memory"`
	Internet    *string `json:"internet"`
}

type jobEnvelope struct {
	Job      jobJSON       `json:"job"`
	Message  *messageJSON  `json:"message,omitempty"`
	Messages []messageJSON `json:"messages,omitempty"`
	Checks   []checkJSON   `json:"checks,omitempty"`
	Replies  []replyJSON   `json:"replies,omitempty"`
}

type jobListEnvelope struct {
	Jobs     []jobJSON `json:"jobs"`
	More     bool      `json:"more"`
	NeedsYou []jobJSON `json:"needs_you,omitempty"`
}

func toJobJSON(job store.Job) jobJSON {
	return jobJSON{
		ID:          job.PublicID,
		Title:       job.Title,
		Status:      job.Status,
		StatusNote:  job.StatusNote,
		Model:       job.Model,
		Thinking:    job.Thinking,
		SafetyCheck: job.SafetyCheck,
		Web:         job.Web,
		Commands:    job.Commands,
		Memory:      job.Memory,
		Internet:    job.Internet,
		OpenedSites: append([]string{}, job.OpenedSites...),
		Jam:         job.Jam,
		CreatedAt:   job.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   job.UpdatedAt.UTC().Format(time.RFC3339),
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
	for _, file := range message.Files {
		answer.Files = append(answer.Files, toFileJSON(file))
	}
	switch message.Role {
	case store.RoleAgent:
		var stored struct {
			Thinking  string `json:"thinking"`
			ToolCalls []struct {
				ID        string                     `json:"id"`
				Name      string                     `json:"name"`
				Arguments map[string]json.RawMessage `json:"arguments"`
			} `json:"tool_calls"`
		}
		if err := json.Unmarshal([]byte(message.Content), &stored); err != nil {
			return messageJSON{}, fmt.Errorf("read stored agent message %d: %w", message.ID, err)
		}
		answer.Thinking = stored.Thinking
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
	if tool == agent.SuggestNote {
		return stepJSON{ID: id, Description: noteStep(arguments), Command: textOrNothing(arguments["text"]), Note: true}
	}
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
	var request struct {
		messageRequest
		jobChangeRequest
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	message, ok := s.messageOrRefusal(w, r, request.messageRequest)
	if !ok || !s.changeIsValid(w, r, request.jobChangeRequest) {
		return
	}
	asked := store.NewJob{Title: titleFrom(message.Text), Message: message}
	for _, allowed := range []struct {
		setting string
		asked   *bool
		on      *bool
	}{
		{newChatSafetyCheckSetting, request.SafetyCheck, &asked.SafetyCheck},
		{newChatWebSetting, request.Web, &asked.Web},
		{newChatCommandsSetting, request.Commands, &asked.Commands},
		{newChatMemorySetting, request.Memory, &asked.Memory},
	} {
		if allowed.asked != nil {
			*allowed.on = *allowed.asked
			continue
		}
		value, _, err := s.store.Setting(r.Context(), allowed.setting)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		*allowed.on = value != outside.SwitchOff
	}
	if request.Internet != nil {
		asked.Internet = *request.Internet
	} else {
		level, _, err := s.store.Setting(r.Context(), newChatInternetSetting)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		asked.Internet = cmp.Or(level, internet.Limited)
	}
	if !s.filesAreAllowed(w, r, asked.Commands, message) {
		return
	}
	if request.Model != nil {
		asked.Model = *request.Model
	} else {
		model, set, err := s.store.Setting(r.Context(), defaultModelSetting)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		if !set {
			s.writeError(w, r, http.StatusConflict, "no_default_model", "Set a default model in the settings before starting a job.")
			return
		}
		asked.Model = model
	}
	usual, _, err := s.store.Setting(r.Context(), llm.ThinkingSetting(defaultModelSetting))
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if asked.Thinking, ok = s.thinkingFor(w, r, asked.Model, request.Thinking, usual); !ok {
		return
	}
	job, first, err := s.store.CreateJob(r.Context(), asked, s.now())
	if errors.Is(err, store.ErrFileMissing) {
		s.writeFileMissing(w, r)
		return
	}
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.live.JobChanged(r.Context(), job.ID)
	s.live.MessageSaved(first)
	s.jobs.Wake()
	s.writeJSON(w, r, http.StatusCreated, jobEnvelope{Job: toJobJSON(job)})
}

func (s *server) putJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobOrRefusal(w, r)
	if !ok {
		return
	}
	var request jobChangeRequest
	if !s.readJSON(w, r, &request) {
		return
	}
	if request == (jobChangeRequest{}) {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "No change was given.")
		return
	}
	if !s.changeIsValid(w, r, request) {
		return
	}
	if request.Model != nil || request.Thinking != nil {
		model := job.Model
		if request.Model != nil {
			model = *request.Model
		}
		level, ok := s.thinkingFor(w, r, model, request.Thinking, job.Thinking)
		if !ok {
			return
		}
		request.Thinking = &level
	}
	job, found, err := s.store.ChangeJob(r.Context(), job.ID, store.JobChange(request))
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !found {
		s.writeJobNotFound(w, r)
		return
	}
	s.live.JobChanged(r.Context(), job.ID)
	s.writeJSON(w, r, http.StatusOK, jobEnvelope{Job: toJobJSON(job)})
}

func (s *server) deleteJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobOrRefusal(w, r)
	if !ok {
		return
	}
	waitingFiles, found, err := s.store.DeleteJob(r.Context(), job.ID)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !found {
		s.writeJobNotFound(w, r)
		return
	}
	s.jobs.Cancel(job.ID)
	s.live.JobDeleted(job)
	s.live.NotesChanged()
	s.headings.ChatDeleted(job.ID)
	if err := s.files.ChatDeleted(waitingFiles); err != nil {
		s.logger.ErrorContext(r.Context(), "a deleted chat's waiting files are left for the next clean-up", "error", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) filesAreAllowed(w http.ResponseWriter, r *http.Request, commands bool, message store.NewMessage) bool {
	if commands || len(message.Files) == 0 {
		return true
	}
	s.writeError(w, r, http.StatusConflict, "commands_off", "This chat can't take files while Commands is off.")
	return false
}

func (s *server) changeIsValid(w http.ResponseWriter, r *http.Request, change jobChangeRequest) bool {
	if change.Internet != nil && !s.levelIsKnown(w, r, "internet", *change.Internet) {
		return false
	}
	return change.Model == nil || s.modelIsUsable(w, r, "model", *change.Model)
}

func (s *server) levelIsKnown(w http.ResponseWriter, r *http.Request, field, level string) bool {
	if slices.Contains(internet.Levels, level) {
		return true
	}
	s.writeError(w, r, http.StatusBadRequest, "invalid_request", field+" must be offline, limited or full.")
	return false
}

func (s *server) getJobs(w http.ResponseWriter, r *http.Request) {
	var before *store.PageMark
	if raw := r.URL.Query().Get("before"); raw != "" {
		at, id, _ := strings.Cut(raw, ",")
		updatedAt, timeErr := time.Parse(time.RFC3339, at)
		parsed, idErr := uuid.Parse(id)
		if timeErr != nil || idErr != nil {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", "before must be a job's updated_at and id, with a comma between them.")
			return
		}
		before = &store.PageMark{UpdatedAt: updatedAt, PublicID: parsed.String()}
	}
	jobs, err := s.store.ListJobs(r.Context(), before, jobsPerPage+1)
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
	if before == nil {
		needing, err := s.store.ListJobsNeedingTheOwner(r.Context())
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		for _, job := range needing {
			list.NeedsYou = append(list.NeedsYou, toJobJSON(job))
		}
	}
	s.writeJSON(w, r, http.StatusOK, list)
}

func (s *server) getJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobOrRefusal(w, r)
	if !ok {
		return
	}
	messages, err := s.store.JobMessages(r.Context(), job.ID)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	checks, err := s.store.JobChecks(r.Context(), job.ID)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	replies, err := s.store.JobReplies(r.Context(), job.ID)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	envelope := jobEnvelope{Job: toJobJSON(job), Messages: make([]messageJSON, 0, len(messages))}
	for _, reply := range replies {
		envelope.Replies = append(envelope.Replies, toReplyJSON(reply))
	}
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
	job, ok := s.jobOrRefusal(w, r)
	if !ok {
		return
	}
	var request messageRequest
	if !s.readJSON(w, r, &request) {
		return
	}
	asked, ok := s.messageOrRefusal(w, r, request)
	if !ok || !s.filesAreAllowed(w, r, job.Commands, asked) {
		return
	}
	job, message, found, err := s.store.AddOwnerMessage(r.Context(), job.ID, asked, s.now())
	if errors.Is(err, store.ErrFileMissing) {
		s.writeFileMissing(w, r)
		return
	}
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
		job, ok := s.jobOrRefusal(w, r)
		if !ok {
			return
		}
		job, outcome, err := end(r.Context(), job.ID, s.now())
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

func (s *server) messageOrRefusal(w http.ResponseWriter, r *http.Request, asked messageRequest) (store.NewMessage, bool) {
	most, err := s.store.Limit(r.Context(), uploads.FilesPerMessage)
	if err != nil {
		s.writeInternalError(w, r, err)
		return store.NewMessage{}, false
	}
	if len(asked.Files) > most {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("A message can hold at most %d files.", most))
		return store.NewMessage{}, false
	}
	text := asked.Message
	if strings.TrimSpace(text) == "" {
		if len(asked.Files) == 0 {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", "The message is empty.")
			return store.NewMessage{}, false
		}
		text = ""
	}
	return store.NewMessage{Text: text, Files: asked.Files}, true
}

func (s *server) writeJobNotFound(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, http.StatusNotFound, "job_not_found", "There is no job with this id.")
}

func (s *server) jobOrRefusal(w http.ResponseWriter, r *http.Request) (store.Job, bool) {
	job, found, err := s.store.FindJobByPublicID(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeInternalError(w, r, err)
		return store.Job{}, false
	}
	if !found {
		s.writeJobNotFound(w, r)
		return store.Job{}, false
	}
	return job, true
}

func titleFrom(message string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	title := []rune(strings.TrimSpace(firstLine))
	if len(title) > titles.MaxLength {
		title = title[:titles.MaxLength]
	}
	return string(title)
}
