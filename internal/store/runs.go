package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var ErrJobNotRunning = errors.New("job is not running")

type RunOutcome int

const (
	RunEnded RunOutcome = iota
	OwnerSpoke
	NotRunning
)

func (s *Store) RequeueRunningJobs(ctx context.Context, at time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, "UPDATE jobs SET status = ?, updated_at = ? WHERE status = ?", StatusQueued, formatTime(at), StatusRunning)
	if err != nil {
		return 0, fmt.Errorf("requeue running jobs: %w", err)
	}
	requeued, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("requeue running jobs: %w", err)
	}
	return requeued, nil
}

func (s *Store) ClaimQueuedJob(ctx context.Context, at time.Time) (Job, bool, error) {
	job, err := scanJob(s.db.QueryRowContext(ctx,
		`UPDATE jobs SET status = ?, status_note = '', updated_at = ?
		WHERE id = (SELECT id FROM jobs WHERE status = ? ORDER BY id LIMIT 1)
		RETURNING `+jobColumns,
		StatusRunning, formatTime(at), StatusQueued).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, fmt.Errorf("claim queued job: %w", err)
	}
	return job, true, nil
}

func (s *Store) AddAgentMessage(ctx context.Context, jobID int64, text, content string, inputTokens, outputTokens int, at time.Time) (Message, error) {
	message, err := s.addRunMessage(ctx, jobID, RoleAgent, text, content, &inputTokens, &outputTokens, at)
	if err != nil {
		return Message{}, fmt.Errorf("add agent message: %w", err)
	}
	return message, nil
}

func (s *Store) AddToolMessage(ctx context.Context, jobID int64, text, content string, at time.Time) (Message, error) {
	message, err := s.addRunMessage(ctx, jobID, RoleTool, text, content, nil, nil, at)
	if err != nil {
		return Message{}, fmt.Errorf("add tool message: %w", err)
	}
	return message, nil
}

func (s *Store) EndRun(ctx context.Context, jobID int64, status, note string, seenMessageID int64, at time.Time) (outcome RunOutcome, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx,
			`UPDATE jobs SET status = ?, status_note = ?, updated_at = ?
			WHERE id = ? AND status = ?
				AND NOT EXISTS (SELECT 1 FROM messages WHERE job_id = ? AND role = ? AND id > ?)`,
			status, note, formatTime(at), jobID, StatusRunning, jobID, RoleOwner, seenMessageID)
		if err != nil {
			return err
		}
		ended, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if ended == 1 {
			outcome = RunEnded
			return nil
		}
		job, found, err := findJob(ctx, tx, jobID)
		if err != nil {
			return err
		}
		if found && job.Status == StatusRunning {
			outcome = OwnerSpoke
		} else {
			outcome = NotRunning
		}
		return nil
	})
	if err != nil {
		return NotRunning, fmt.Errorf("end run: %w", err)
	}
	return outcome, nil
}

func (s *Store) addRunMessage(ctx context.Context, jobID int64, role, text, content string, inputTokens, outputTokens *int, at time.Time) (message Message, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE jobs SET updated_at = ? WHERE id = ? AND status = ?", formatTime(at), jobID, StatusRunning)
		if err != nil {
			return err
		}
		running, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if running == 0 {
			return ErrJobNotRunning
		}
		message, err = scanMessage(tx.QueryRowContext(ctx,
			`INSERT INTO messages (job_id, role, content_text, content_json, input_tokens, output_tokens, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING `+messageColumns,
			jobID, role, text, content, inputTokens, outputTokens, formatTime(at)).Scan)
		return err
	})
	return message, err
}

func (s *Store) OwnerSpokeSince(ctx context.Context, jobID, messageID int64) (spoke bool, err error) {
	err = s.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM messages WHERE job_id = ? AND role = ? AND id > ?)",
		jobID, RoleOwner, messageID).Scan(&spoke)
	if err != nil {
		return false, fmt.Errorf("look for the owner's messages: %w", err)
	}
	return spoke, nil
}
