package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	NoteAdd    = "add"
	NoteChange = "change"
	NoteRemove = "remove"
)

var (
	NoteLength = Limit{Setting: "note_length", Start: 500, Least: 100, Most: 2000}
	MemorySize = Limit{Setting: "memory_size", Start: 8192, Least: 2048, Most: 65536}
)

type NoteTooLongError struct {
	Most int
}

func (e NoteTooLongError) Error() string {
	return fmt.Sprintf("A note can be up to %d characters.", e.Most)
}

var (
	ErrNoteEmpty          = errors.New("the note is empty")
	ErrNoteKnown          = errors.New("the same note is already there")
	ErrNoteMissing        = errors.New("there is no such note")
	ErrNoteBusy           = errors.New("a request about this note is already waiting")
	ErrNoteRequestMissing = errors.New("there is no such request")
	ErrMemoryFull         = errors.New("memory is full")
)

type Note struct {
	ID          int64
	Text        string
	JobPublicID string
	JobTitle    string
	ChatDeleted bool
	UpdatedAt   time.Time
}

type NoteRequest struct {
	ID          int64
	Action      string
	NoteID      int64
	Text        string
	JobPublicID string
	JobTitle    string
	ChatDeleted bool
	CreatedAt   time.Time
}

type Memory struct {
	Notes   []Note
	Waiting []NoteRequest
}

func (m Memory) Size() int {
	size := 0
	for _, note := range m.Notes {
		size += len(note.Text)
	}
	return size
}

func (m Memory) after(request NoteRequest) (Memory, error) {
	if request.Action != NoteRemove {
		for _, note := range m.Notes {
			if note.Text == request.Text && (request.Action == NoteAdd || note.ID != request.NoteID) {
				return Memory{}, ErrNoteKnown
			}
		}
	}
	if request.Action == NoteAdd {
		return Memory{Notes: append([]Note{{Text: request.Text}}, m.Notes...)}, nil
	}
	changed := Memory{}
	found := false
	for _, note := range m.Notes {
		if note.ID == request.NoteID {
			found = true
			if request.Action == NoteRemove {
				continue
			}
			note.Text = request.Text
		}
		changed.Notes = append(changed.Notes, note)
	}
	if !found {
		return Memory{}, ErrNoteMissing
	}
	return changed, nil
}

func (m Memory) fits(request NoteRequest, most int) error {
	changed, err := m.after(request)
	if err != nil {
		return err
	}
	if size := changed.Size(); size > most && size > m.Size() {
		return ErrMemoryFull
	}
	return nil
}

func (s *Store) Memory(ctx context.Context) (memory Memory, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		memory, err = readMemory(ctx, tx)
		return err
	})
	if err != nil {
		return Memory{}, fmt.Errorf("read memory: %w", err)
	}
	return memory, nil
}

func (s *Store) AddNote(ctx context.Context, text string, at time.Time) error {
	return s.ownChange(ctx, NoteRequest{Action: NoteAdd, Text: text}, at)
}

func (s *Store) ChangeNote(ctx context.Context, id int64, text string, at time.Time) error {
	return s.ownChange(ctx, NoteRequest{Action: NoteChange, NoteID: id, Text: text}, at)
}

func (s *Store) DeleteNote(ctx context.Context, id int64, at time.Time) error {
	return s.ownChange(ctx, NoteRequest{Action: NoteRemove, NoteID: id}, at)
}

type memoryLimits struct {
	note, memory int
}

func (s *Store) memoryLimits(ctx context.Context) (limits memoryLimits, err error) {
	if limits.note, err = s.Limit(ctx, NoteLength); err != nil {
		return limits, err
	}
	limits.memory, err = s.Limit(ctx, MemorySize)
	return limits, err
}

func (s *Store) ownChange(ctx context.Context, asked NoteRequest, at time.Time) error {
	limits, err := s.memoryLimits(ctx)
	if err != nil {
		return err
	}
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		request, err := tidyRequest(asked, limits.note)
		if err != nil {
			return err
		}
		return applyToMemory(ctx, tx, request, nil, limits.memory, at)
	})
	if err != nil {
		return fmt.Errorf("%s note: %w", asked.Action, err)
	}
	return nil
}

func (s *Store) SuggestNote(ctx context.Context, jobID int64, asked NoteRequest, at time.Time) error {
	limits, err := s.memoryLimits(ctx)
	if err != nil {
		return err
	}
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		request, err := tidyRequest(asked, limits.note)
		if err != nil {
			return err
		}
		memory, err := readMemory(ctx, tx)
		if err != nil {
			return err
		}
		expected := Memory{Notes: memory.Notes}
		for _, waiting := range memory.Waiting {
			if request.Action != NoteAdd && waiting.NoteID == request.NoteID {
				return ErrNoteBusy
			}
			if changed, err := expected.after(waiting); err == nil {
				expected = changed
			}
		}
		if err := expected.fits(request, limits.memory); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO note_requests (job_id, action, note_id, text, created_at) VALUES (?, ?, ?, ?, ?)",
			jobID, request.Action, noteOrNull(request), request.Text, formatTime(at))
		return err
	})
	if err != nil {
		return fmt.Errorf("suggest note: %w", err)
	}
	return nil
}

func (s *Store) AnswerNoteRequest(ctx context.Context, id int64, allowed bool, at time.Time) error {
	limits, err := s.memoryLimits(ctx)
	if err != nil {
		return err
	}
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		var request NoteRequest
		var jobID, noteID sql.NullInt64
		err := tx.QueryRowContext(ctx, "DELETE FROM note_requests WHERE id = ? RETURNING job_id, action, note_id, text", id).
			Scan(&jobID, &request.Action, &noteID, &request.Text)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoteRequestMissing
		}
		if err != nil || !allowed {
			return err
		}
		request.NoteID = noteID.Int64
		return applyToMemory(ctx, tx, request, &jobID, limits.memory, at)
	})
	if err != nil {
		return fmt.Errorf("answer note request: %w", err)
	}
	return nil
}

func applyToMemory(ctx context.Context, tx *sql.Tx, request NoteRequest, from *sql.NullInt64, most int, at time.Time) error {
	memory, err := readMemory(ctx, tx)
	if err != nil {
		return err
	}
	if err := memory.fits(request, most); err != nil {
		return err
	}
	switch request.Action {
	case NoteAdd:
		_, err = tx.ExecContext(ctx, "INSERT INTO notes (text, job_id, chat_deleted, updated_at) VALUES (?, ?, ?, ?)", request.Text, from, from != nil && !from.Valid, formatTime(at))
	case NoteChange:
		_, err = tx.ExecContext(ctx, "UPDATE notes SET text = ?, job_id = COALESCE(?, job_id), updated_at = ? WHERE id = ?", request.Text, from, formatTime(at), request.NoteID)
	case NoteRemove:
		_, err = tx.ExecContext(ctx, "DELETE FROM notes WHERE id = ?", request.NoteID)
	}
	return err
}

func tidyRequest(request NoteRequest, longest int) (NoteRequest, error) {
	if request.Action == NoteRemove {
		request.Text = ""
		return request, nil
	}
	request.Text = strings.Join(strings.Fields(request.Text), " ")
	switch {
	case request.Text == "":
		return NoteRequest{}, ErrNoteEmpty
	case utf8.RuneCountInString(request.Text) > longest:
		return NoteRequest{}, NoteTooLongError{Most: longest}
	}
	return request, nil
}

func noteOrNull(request NoteRequest) sql.NullInt64 {
	return sql.NullInt64{Int64: request.NoteID, Valid: request.Action != NoteAdd}
}

func readMemory(ctx context.Context, tx *sql.Tx) (Memory, error) {
	memory := Memory{Notes: []Note{}, Waiting: []NoteRequest{}}
	err := readRows(ctx, tx, func(scan func(dest ...any) error) error {
		var note Note
		var at string
		if err := scan(&note.ID, &note.Text, &note.JobPublicID, &note.JobTitle, &note.ChatDeleted, &at); err != nil {
			return err
		}
		var err error
		note.UpdatedAt, err = time.Parse(time.RFC3339, at)
		memory.Notes = append(memory.Notes, note)
		return err
	}, `SELECT notes.id, text, COALESCE(public_id, ''), COALESCE(title, ''), job_id IS NULL AND chat_deleted, notes.updated_at
		FROM notes LEFT JOIN jobs ON jobs.id = job_id ORDER BY notes.updated_at DESC, notes.id DESC`)
	if err != nil {
		return Memory{}, err
	}
	err = readRows(ctx, tx, func(scan func(dest ...any) error) error {
		var request NoteRequest
		var at string
		if err := scan(&request.ID, &request.Action, &request.NoteID, &request.Text, &request.JobPublicID, &request.JobTitle, &request.ChatDeleted, &at); err != nil {
			return err
		}
		var err error
		request.CreatedAt, err = time.Parse(time.RFC3339, at)
		memory.Waiting = append(memory.Waiting, request)
		return err
	}, `SELECT note_requests.id, action, COALESCE(note_id, 0), text, COALESCE(public_id, ''), COALESCE(title, ''), job_id IS NULL, note_requests.created_at
		FROM note_requests LEFT JOIN jobs ON jobs.id = job_id ORDER BY note_requests.id`)
	return memory, err
}

func readRows(ctx context.Context, tx *sql.Tx, read func(scan func(dest ...any) error) error, query string) error {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}
