package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	VerdictAllowed   = "allowed"
	VerdictRefused   = "refused"
	VerdictUnclear   = "unclear"
	VerdictUnchecked = "unchecked"

	AnswerAllowed = "allowed"
	AnswerDenied  = "denied"

	checkColumns = "id, job_id, " + jobPublicID + ", message_id, call_id, server, tool, arguments, reason, verdict, note, pending, answer, started, created_at"
)

var ErrCheckNotWaiting = errors.New("the call is not waiting for an answer")

type Check struct {
	ID          int64
	JobID       int64
	JobPublicID string
	MessageID   int64
	CallID      string
	Server      string
	Tool        string
	Arguments   string
	Reason      string
	Verdict     string
	Note        string
	Pending     bool
	Answer      string
	Started     bool
	CreatedAt   time.Time
}

func (s *Store) AddCheck(ctx context.Context, check Check, at time.Time) (Check, error) {
	saved, err := scanCheck(s.db.QueryRowContext(ctx,
		`INSERT INTO checks (job_id, message_id, call_id, server, tool, arguments, reason, verdict, note, pending, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING `+checkColumns,
		check.JobID, check.MessageID, check.CallID, check.Server, check.Tool, check.Arguments, check.Reason, check.Verdict, check.Note, check.Pending, formatTime(at)).Scan)
	if err != nil {
		return Check{}, fmt.Errorf("add check: %w", err)
	}
	return saved, nil
}

func (s *Store) JobChecks(ctx context.Context, jobID int64) ([]Check, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+checkColumns+" FROM checks WHERE job_id = ? AND message_id IN (SELECT id FROM messages WHERE set_aside IS NULL) ORDER BY id", jobID)
	if err != nil {
		return nil, fmt.Errorf("read job checks: %w", err)
	}
	defer rows.Close()

	checks := []Check{}
	for rows.Next() {
		check, err := scanCheck(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("read job checks: %w", err)
		}
		checks = append(checks, check)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read job checks: %w", err)
	}
	return checks, nil
}

func (s *Store) StartCheck(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE checks SET started = 1 WHERE id = ?", id); err != nil {
		return fmt.Errorf("start check: %w", err)
	}
	return nil
}

func (s *Store) AnswerCheck(ctx context.Context, jobID, checkID int64, answer string, at time.Time) (job Job, check Check, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE jobs SET status = ?, status_note = '', updated_at = ?
			WHERE id = ? AND status = ? AND EXISTS (SELECT 1 FROM checks WHERE id = ? AND job_id = jobs.id AND pending = 1)`,
			StatusQueued, formatTime(at), jobID, StatusWaiting, checkID)
		if err != nil {
			return err
		}
		queued, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if queued == 0 {
			return ErrCheckNotWaiting
		}
		check, err = scanCheck(tx.QueryRowContext(ctx,
			"UPDATE checks SET pending = 0, answer = ? WHERE id = ? RETURNING "+checkColumns, answer, checkID).Scan)
		if err != nil {
			return err
		}
		job, _, err = findJob(ctx, tx, jobID)
		return err
	})
	if err != nil {
		return Job{}, Check{}, fmt.Errorf("answer check: %w", err)
	}
	return job, check, nil
}

func (s *Store) DenyPendingChecks(ctx context.Context, jobID int64) error {
	if err := denyPendingChecks(ctx, s.db, jobID); err != nil {
		return fmt.Errorf("deny pending checks: %w", err)
	}
	return nil
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func denyPendingChecks(ctx context.Context, db execer, jobID int64) error {
	_, err := db.ExecContext(ctx, "UPDATE checks SET pending = 0, answer = ? WHERE job_id = ? AND pending = 1", AnswerDenied, jobID)
	return err
}

func scanCheck(scan func(dest ...any) error) (Check, error) {
	var check Check
	var createdAt string
	if err := scan(&check.ID, &check.JobID, &check.JobPublicID, &check.MessageID, &check.CallID, &check.Server, &check.Tool, &check.Arguments, &check.Reason,
		&check.Verdict, &check.Note, &check.Pending, &check.Answer, &check.Started, &createdAt); err != nil {
		return Check{}, err
	}
	var err error
	check.CreatedAt, err = time.Parse(time.RFC3339, createdAt)
	return check, err
}
