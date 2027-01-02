package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/aaronburt/jamjar/internal/internet"
)

const (
	StatusQueued  = "queued"
	StatusRunning = "running"
	StatusWaiting = "waiting"
	StatusDone    = "done"
	StatusFailed  = "failed"
	StatusStopped = "stopped"

	RoleOwner = "owner"
	RoleAgent = "agent"
	RoleTool  = "tool"

	jobColumns     = "id, public_id, title, status, status_note, model, thinking, safety_check, web, commands, memory, internet, opened_sites, jam, created_at, updated_at"
	jobPublicID    = "(SELECT public_id FROM jobs WHERE jobs.id = job_id)"
	messageColumns = "id, job_id, " + jobPublicID + ", role, content_text, content_json, input_tokens, output_tokens, created_at"
)

var jams = []string{"raspberry", "apricot", "greengage", "blackcurrant", "blueberry"}

type Job struct {
	ID          int64
	PublicID    string
	Title       string
	Status      string
	StatusNote  string
	Model       string
	Thinking    string
	SafetyCheck bool
	Web         bool
	Commands    bool
	Memory      bool
	Internet    string
	OpenedSites []string
	Jam         string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Message struct {
	ID           int64
	JobID        int64
	JobPublicID  string
	Role         string
	Text         string
	Content      string
	InputTokens  *int
	OutputTokens *int
	CreatedAt    time.Time
	Files        []File
}

type NewMessage struct {
	Text  string
	Files []string
}

type NewJob struct {
	Title       string
	Model       string
	Thinking    string
	SafetyCheck bool
	Web         bool
	Commands    bool
	Memory      bool
	Internet    string
	Message     NewMessage
}

type JobChange struct {
	Model       *string
	Thinking    *string
	SafetyCheck *bool
	Web         *bool
	Commands    *bool
	Memory      *bool
	Internet    *string
}

type EndOutcome int

const (
	Ended EndOutcome = iota
	AlreadyEnded
	JobMissing
)

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *Store) CreateJob(ctx context.Context, asked NewJob, at time.Time) (job Job, message Message, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		jam, err := nextJam(ctx, tx)
		if err != nil {
			return err
		}
		publicID := uuid.NewV7().String()
		level := cmp.Or(asked.Internet, internet.Offline)
		result, err := tx.ExecContext(ctx,
			"INSERT INTO jobs (public_id, title, status, model, thinking, safety_check, web, commands, memory, internet, jam, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			publicID, asked.Title, StatusQueued, asked.Model, asked.Thinking, asked.SafetyCheck, asked.Web, asked.Commands, asked.Memory, level, jam, formatTime(at), formatTime(at))
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		job = Job{ID: id, PublicID: publicID, Title: asked.Title, Status: StatusQueued, Model: asked.Model, Thinking: asked.Thinking, SafetyCheck: asked.SafetyCheck, Web: asked.Web, Commands: asked.Commands, Memory: asked.Memory, Internet: level, Jam: jam, CreatedAt: storedTime(at), UpdatedAt: storedTime(at)}
		if message, err = insertOwnerMessage(ctx, tx, id, asked.Message, at); err != nil || asked.Title != "" || len(message.Files) == 0 {
			return err
		}
		job.Title = message.Files[0].Name
		_, err = tx.ExecContext(ctx, "UPDATE jobs SET title = ? WHERE id = ?", job.Title, id)
		return err
	})
	if err != nil {
		return Job{}, Message{}, fmt.Errorf("create job: %w", err)
	}
	return job, message, nil
}

func (s *Store) FindJob(ctx context.Context, id int64) (Job, bool, error) {
	job, found, err := findJob(ctx, s.db, id)
	if err != nil {
		return Job{}, false, fmt.Errorf("find job: %w", err)
	}
	return job, found, nil
}

func (s *Store) FindJobByPublicID(ctx context.Context, publicID string) (Job, bool, error) {
	job, found, err := findJobWhere(ctx, s.db, "public_id = ?", publicID)
	if err != nil {
		return Job{}, false, fmt.Errorf("find job by its public id: %w", err)
	}
	return job, found, nil
}

type PageMark struct {
	UpdatedAt time.Time
	PublicID  string
}

func (s *Store) ListJobs(ctx context.Context, before *PageMark, limit int) ([]Job, error) {
	query := "SELECT " + jobColumns + " FROM jobs ORDER BY updated_at DESC, public_id DESC LIMIT ?"
	args := []any{limit}
	if before != nil {
		query = "SELECT " + jobColumns + " FROM jobs WHERE (updated_at, public_id) < (?, ?) ORDER BY updated_at DESC, public_id DESC LIMIT ?"
		args = []any{formatTime(before.UpdatedAt), before.PublicID, limit}
	}
	return s.readJobs(ctx, query, args...)
}

func (s *Store) ListJobsNeedingTheOwner(ctx context.Context) ([]Job, error) {
	return s.readJobs(ctx, "SELECT "+jobColumns+" FROM jobs WHERE status IN (?, ?) ORDER BY updated_at DESC, public_id DESC", StatusWaiting, StatusFailed)
}

func (s *Store) readJobs(ctx context.Context, query string, args ...any) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	jobs := []Job{}
	for rows.Next() {
		job, err := scanJob(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("list jobs: %w", err)
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	return jobs, nil
}

func (s *Store) JobMessages(ctx context.Context, jobID int64) ([]Message, error) {
	files, err := s.jobFiles(ctx, jobID)
	if err != nil {
		return nil, fmt.Errorf("read job messages: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+" FROM messages WHERE job_id = ? AND set_aside IS NULL ORDER BY id", jobID)
	if err != nil {
		return nil, fmt.Errorf("read job messages: %w", err)
	}
	defer rows.Close()

	messages := []Message{}
	for rows.Next() {
		message, err := scanMessage(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("read job messages: %w", err)
		}
		message.Files = files[message.ID]
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read job messages: %w", err)
	}
	return messages, nil
}

func (s *Store) AddOwnerMessage(ctx context.Context, jobID int64, asked NewMessage, at time.Time) (job Job, message Message, found bool, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE jobs SET updated_at = ?,
				status_note = CASE WHEN status IN (?, ?) THEN status_note ELSE '' END,
				status = CASE WHEN status IN (?, ?) THEN status ELSE ? END
			WHERE id = ?`,
			formatTime(at), StatusQueued, StatusRunning, StatusQueued, StatusRunning, StatusQueued, jobID)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil || rows == 0 {
			return err
		}
		found = true
		if err := denyPendingChecks(ctx, tx, jobID); err != nil {
			return err
		}
		if message, err = insertOwnerMessage(ctx, tx, jobID, asked, at); err != nil {
			return err
		}
		job, _, err = findJob(ctx, tx, jobID)
		return err
	})
	if err != nil {
		return Job{}, Message{}, false, fmt.Errorf("add owner message: %w", err)
	}
	return job, message, found, nil
}

func (s *Store) ChangeJob(ctx context.Context, jobID int64, change JobChange) (Job, bool, error) {
	job, err := scanJob(s.db.QueryRowContext(ctx,
		"UPDATE jobs SET model = COALESCE(?, model), thinking = COALESCE(?, thinking), safety_check = COALESCE(?, safety_check), web = COALESCE(?, web), commands = COALESCE(?, commands), memory = COALESCE(?, memory), opened_sites = CASE WHEN COALESCE(?, internet) = internet THEN opened_sites ELSE '' END, internet = COALESCE(?, internet) WHERE id = ? RETURNING "+jobColumns,
		change.Model, change.Thinking, change.SafetyCheck, change.Web, change.Commands, change.Memory, change.Internet, change.Internet, jobID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, fmt.Errorf("change job: %w", err)
	}
	return job, true, nil
}

func (s *Store) StopJob(ctx context.Context, jobID int64, at time.Time) (Job, EndOutcome, error) {
	return s.endJob(ctx, jobID, StatusStopped, []string{StatusDone, StatusFailed, StatusStopped}, at)
}

func (s *Store) MarkJobDone(ctx context.Context, jobID int64, at time.Time) (Job, EndOutcome, error) {
	return s.endJob(ctx, jobID, StatusDone, []string{StatusDone}, at)
}

func (s *Store) endJob(ctx context.Context, jobID int64, status string, endings []string, at time.Time) (job Job, outcome EndOutcome, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		args := []any{status, formatTime(at), jobID}
		for _, ending := range endings {
			args = append(args, ending)
		}
		result, err := tx.ExecContext(ctx,
			"UPDATE jobs SET status = ?, status_note = '', updated_at = ? WHERE id = ? AND status NOT IN (?"+strings.Repeat(", ?", len(endings)-1)+")",
			args...)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		var found bool
		if job, found, err = findJob(ctx, tx, jobID); err != nil {
			return err
		}
		switch {
		case !found:
			outcome = JobMissing
		case rows == 0:
			outcome = AlreadyEnded
		default:
			outcome = Ended
		}
		return nil
	})
	if err != nil {
		return Job{}, JobMissing, fmt.Errorf("set job to %s: %w", status, err)
	}
	return job, outcome, nil
}

func (s *Store) SetJobStatus(ctx context.Context, jobID int64, status string, at time.Time) error {
	result, err := s.db.ExecContext(ctx, "UPDATE jobs SET status = ?, updated_at = ? WHERE id = ?", status, formatTime(at), jobID)
	if err != nil {
		return fmt.Errorf("set job status: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("set job status: %w", err)
	}
	if rows != 1 {
		return fmt.Errorf("set job status: no job %d", jobID)
	}
	return nil
}

func (s *Store) inTransaction(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := work(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

func insertOwnerMessage(ctx context.Context, tx *sql.Tx, jobID int64, asked NewMessage, at time.Time) (Message, error) {
	content, err := json.Marshal(map[string]string{"text": asked.Text})
	if err != nil {
		return Message{}, err
	}
	message, err := scanMessage(tx.QueryRowContext(ctx,
		"INSERT INTO messages (job_id, role, content_text, content_json, created_at) VALUES (?, ?, ?, ?, ?) RETURNING "+messageColumns,
		jobID, RoleOwner, asked.Text, string(content), formatTime(at)).Scan)
	if err != nil {
		return Message{}, err
	}
	message.Files, err = attachFiles(ctx, tx, message.ID, asked.Files)
	return message, err
}

func findJob(ctx context.Context, db queryer, id int64) (Job, bool, error) {
	return findJobWhere(ctx, db, "id = ?", id)
}

func findJobWhere(ctx context.Context, db queryer, condition string, arg any) (Job, bool, error) {
	job, err := scanJob(db.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM jobs WHERE "+condition, arg).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	return job, true, nil
}

func nextJam(ctx context.Context, q queryer) (string, error) {
	var newest string
	err := q.QueryRowContext(ctx, "SELECT jam FROM jobs ORDER BY id DESC LIMIT 1").Scan(&newest)
	if errors.Is(err, sql.ErrNoRows) {
		return jams[0], nil
	}
	if err != nil {
		return "", err
	}
	return jams[(slices.Index(jams, newest)+1)%len(jams)], nil
}

func scanJob(scan func(dest ...any) error) (Job, error) {
	var job Job
	var openedSites, createdAt, updatedAt string
	if err := scan(&job.ID, &job.PublicID, &job.Title, &job.Status, &job.StatusNote, &job.Model, &job.Thinking, &job.SafetyCheck, &job.Web, &job.Commands, &job.Memory, &job.Internet, &openedSites, &job.Jam, &createdAt, &updatedAt); err != nil {
		return Job{}, err
	}
	if openedSites != "" {
		job.OpenedSites = strings.Fields(openedSites)
	}
	var err error
	if job.CreatedAt, err = time.Parse(time.RFC3339, createdAt); err != nil {
		return Job{}, err
	}
	if job.UpdatedAt, err = time.Parse(time.RFC3339, updatedAt); err != nil {
		return Job{}, err
	}
	return job, nil
}

func scanMessage(scan func(dest ...any) error) (Message, error) {
	var message Message
	var inputTokens, outputTokens sql.NullInt64
	var createdAt string
	if err := scan(&message.ID, &message.JobID, &message.JobPublicID, &message.Role, &message.Text, &message.Content, &inputTokens, &outputTokens, &createdAt); err != nil {
		return Message{}, err
	}
	if inputTokens.Valid {
		tokens := int(inputTokens.Int64)
		message.InputTokens = &tokens
	}
	if outputTokens.Valid {
		tokens := int(outputTokens.Int64)
		message.OutputTokens = &tokens
	}
	var err error
	if message.CreatedAt, err = time.Parse(time.RFC3339, createdAt); err != nil {
		return Message{}, err
	}
	return message, nil
}

func storedTime(at time.Time) time.Time {
	return at.UTC().Truncate(time.Second)
}
