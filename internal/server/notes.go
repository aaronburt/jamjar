package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/aaronburt/jamjar/internal/store"
)

var noteSteps = map[string]string{
	store.NoteAdd:    "Suggested a note for memory",
	store.NoteChange: "Suggested changing a note in memory",
	store.NoteRemove: "Suggested removing a note from memory",
}

var noteRefusals = []struct {
	err     error
	status  int
	code    string
	message string
}{
	{store.ErrNoteEmpty, http.StatusBadRequest, "invalid_request", "The note is empty."},
	{store.ErrNoteKnown, http.StatusConflict, "note_known", "Memory already holds this note."},
	{store.ErrNoteMissing, http.StatusNotFound, "note_not_found", "There is no note with this id."},
	{store.ErrNoteRequestMissing, http.StatusNotFound, "note_not_found", "This note is no longer waiting for an answer."},
	{store.ErrMemoryFull, http.StatusConflict, "memory_full", "Memory is full. Delete or shorten a note first."},
}

type noteJSON struct {
	ID          int64  `json:"id"`
	Text        string `json:"text"`
	JobID       string `json:"job_id,omitempty"`
	JobTitle    string `json:"job_title,omitempty"`
	ChatDeleted bool   `json:"chat_deleted,omitempty"`
	UpdatedAt   string `json:"updated_at"`
}

type noteRequestJSON struct {
	ID          int64  `json:"id"`
	Action      string `json:"action"`
	NoteID      int64  `json:"note_id,omitempty"`
	Text        string `json:"text"`
	JobID       string `json:"job_id,omitempty"`
	JobTitle    string `json:"job_title,omitempty"`
	ChatDeleted bool   `json:"chat_deleted,omitempty"`
	CreatedAt   string `json:"created_at"`
}

type memoryJSON struct {
	Notes   []noteJSON        `json:"notes"`
	Waiting []noteRequestJSON `json:"waiting"`
	Used    int               `json:"used"`
	Most    int               `json:"most"`
	Longest int               `json:"longest"`
}

func noteStep(arguments map[string]json.RawMessage) string {
	if description, known := noteSteps[textOrNothing(arguments["action"])]; known {
		return description
	}
	return noteSteps[store.NoteAdd]
}

func (s *server) getNotes(w http.ResponseWriter, r *http.Request) {
	memory, err := s.store.Memory(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	most, err := s.store.Limit(r.Context(), store.MemorySize)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	longest, err := s.store.Limit(r.Context(), store.NoteLength)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	answer := memoryJSON{Notes: []noteJSON{}, Waiting: []noteRequestJSON{}, Used: memory.Size(), Most: most, Longest: longest}
	for _, note := range memory.Notes {
		answer.Notes = append(answer.Notes, noteJSON{ID: note.ID, Text: note.Text, JobID: note.JobPublicID, JobTitle: note.JobTitle, ChatDeleted: note.ChatDeleted, UpdatedAt: note.UpdatedAt.UTC().Format(time.RFC3339)})
	}
	for _, request := range memory.Waiting {
		answer.Waiting = append(answer.Waiting, noteRequestJSON{
			ID: request.ID, Action: request.Action, NoteID: request.NoteID, Text: request.Text,
			JobID: request.JobPublicID, JobTitle: request.JobTitle, ChatDeleted: request.ChatDeleted, CreatedAt: request.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	s.writeJSON(w, r, http.StatusOK, answer)
}

func (s *server) postNote(w http.ResponseWriter, r *http.Request) {
	if text, ok := s.noteTextOrRefusal(w, r); ok {
		s.noteChanged(w, r, s.store.AddNote(r.Context(), text, s.now()))
	}
}

func (s *server) putNote(w http.ResponseWriter, r *http.Request) {
	id, ok := s.noteIDOrRefusal(w, r)
	if !ok {
		return
	}
	if text, ok := s.noteTextOrRefusal(w, r); ok {
		s.noteChanged(w, r, s.store.ChangeNote(r.Context(), id, text, s.now()))
	}
}

func (s *server) deleteNote(w http.ResponseWriter, r *http.Request) {
	if id, ok := s.noteIDOrRefusal(w, r); ok {
		s.noteChanged(w, r, s.store.DeleteNote(r.Context(), id, s.now()))
	}
}

func (s *server) postNoteAnswer(w http.ResponseWriter, r *http.Request) {
	id, ok := s.noteIDOrRefusal(w, r)
	if !ok {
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
	s.noteChanged(w, r, s.store.AnswerNoteRequest(r.Context(), id, request.Answer == store.AnswerAllowed, s.now()))
}

func (s *server) noteChanged(w http.ResponseWriter, r *http.Request, err error) {
	var tooLong store.NoteTooLongError
	if errors.As(err, &tooLong) {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", tooLong.Error())
		return
	}
	for _, refusal := range noteRefusals {
		if errors.Is(err, refusal.err) {
			s.writeError(w, r, refusal.status, refusal.code, refusal.message)
			return
		}
	}
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.live.NotesChanged()
	s.getNotes(w, r)
}

func (s *server) noteTextOrRefusal(w http.ResponseWriter, r *http.Request) (string, bool) {
	var request struct {
		Text string `json:"text"`
	}
	ok := s.readJSON(w, r, &request)
	return request.Text, ok
}

func (s *server) noteIDOrRefusal(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.writeError(w, r, http.StatusNotFound, "note_not_found", "There is no note with this id.")
	}
	return id, err == nil
}
