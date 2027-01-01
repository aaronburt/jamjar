package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrJobBusy      = errors.New("the job is working or waits for an answer")
	ErrReplyMissing = errors.New("there is no such reply")
	ErrJobMissing   = errors.New("there is no such job")
)

type Reply struct {
	MessageID int64
	Place     int
	Count     int
	StartedAt time.Time
}

func (s *Store) JobReplies(ctx context.Context, jobID int64) ([]Reply, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT message_id, place, (SELECT MAX(place) FROM replies AS every WHERE every.message_id = replies.message_id), started_at
		FROM replies WHERE shown = 1 AND message_id IN (SELECT id FROM messages WHERE job_id = ?) ORDER BY message_id`, jobID)
	if err != nil {
		return nil, fmt.Errorf("read job replies: %w", err)
	}
	defer rows.Close()

	replies := []Reply{}
	for rows.Next() {
		var reply Reply
		var startedAt string
		if err := rows.Scan(&reply.MessageID, &reply.Place, &reply.Count, &startedAt); err != nil {
			return nil, fmt.Errorf("read job replies: %w", err)
		}
		if reply.StartedAt, err = time.Parse(time.RFC3339, startedAt); err != nil {
			return nil, fmt.Errorf("read job replies: %w", err)
		}
		replies = append(replies, reply)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read job replies: %w", err)
	}
	return replies, nil
}

func (s *Store) RegenerateReply(ctx context.Context, jobID int64, at time.Time) (job Job, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		if err := refuseWhenBusy(ctx, tx, jobID); err != nil {
			return err
		}
		if err := denyPendingChecks(ctx, tx, jobID); err != nil {
			return err
		}
		asked, err := lastOwnerMessage(ctx, tx, jobID)
		if err != nil {
			return err
		}
		if err := setReplyAside(ctx, tx, jobID, asked); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"INSERT INTO replies (message_id, place, shown, started_at) VALUES (?, (SELECT COALESCE(MAX(place), 0) + 1 FROM replies WHERE message_id = ?), 1, ?)",
			asked, asked, formatTime(at))
		if err != nil {
			return err
		}
		job, err = scanJob(tx.QueryRowContext(ctx,
			"UPDATE jobs SET status = ?, status_note = '', updated_at = ? WHERE id = ? RETURNING "+jobColumns,
			StatusQueued, formatTime(at), jobID).Scan)
		return err
	})
	if err != nil {
		return Job{}, fmt.Errorf("regenerate reply: %w", err)
	}
	return job, nil
}

func (s *Store) ShowReply(ctx context.Context, jobID, messageID int64, place int) (job Job, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		if err := refuseWhenBusy(ctx, tx, jobID); err != nil {
			return err
		}
		var replyID int64
		var status, note string
		var shown bool
		err := tx.QueryRowContext(ctx,
			"SELECT id, status, status_note, shown FROM replies WHERE message_id = ? AND place = ? AND message_id IN (SELECT id FROM messages WHERE job_id = ?)",
			messageID, place, jobID).Scan(&replyID, &status, &note, &shown)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrReplyMissing
		}
		if err != nil {
			return err
		}
		if !shown {
			if err := switchReply(ctx, tx, jobID, messageID, replyID, status, note); err != nil {
				return err
			}
		}
		job, _, err = findJob(ctx, tx, jobID)
		return err
	})
	if err != nil {
		return Job{}, fmt.Errorf("show reply: %w", err)
	}
	return job, nil
}

func switchReply(ctx context.Context, tx *sql.Tx, jobID, messageID, replyID int64, status, note string) error {
	if err := setReplyAside(ctx, tx, jobID, messageID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE messages SET set_aside = NULL WHERE set_aside = ?", replyID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE replies SET shown = 1 WHERE id = ?", replyID); err != nil {
		return err
	}
	last, err := lastOwnerMessage(ctx, tx, jobID)
	if err != nil || last != messageID {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE jobs SET status = ?, status_note = ? WHERE id = ?", status, note, jobID)
	return err
}

func setReplyAside(ctx context.Context, tx *sql.Tx, jobID, messageID int64) error {
	var written int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE job_id = ? AND role = ? AND set_aside IS NULL
		AND id > ? AND id < COALESCE((SELECT MIN(id) FROM messages WHERE job_id = ? AND role = ? AND id > ?), id + 1)`,
		jobID, RoleAgent, messageID, jobID, RoleOwner, messageID).Scan(&written)
	if err != nil {
		return err
	}
	if written == 0 {
		_, err := tx.ExecContext(ctx, "DELETE FROM replies WHERE message_id = ? AND shown = 1", messageID)
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO replies (message_id, place, shown, started_at) SELECT id, 1, 1, created_at FROM messages
		WHERE id = ? AND NOT EXISTS (SELECT 1 FROM replies WHERE message_id = ?)`, messageID, messageID)
	if err != nil {
		return err
	}
	var replyID int64
	err = tx.QueryRowContext(ctx,
		`UPDATE replies SET shown = 0, status = jobs.status, status_note = jobs.status_note FROM jobs
		WHERE jobs.id = ? AND message_id = ? AND shown = 1 RETURNING replies.id`, jobID, messageID).Scan(&replyID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`WITH written AS (
			SELECT id, (SELECT MAX(asker.id) FROM messages AS asker
				WHERE asker.job_id = messages.job_id AND asker.role = ? AND asker.set_aside IS NULL AND asker.id <= messages.id) AS asked_by
			FROM messages WHERE job_id = ? AND role <> ? AND set_aside IS NULL AND id > ?
		)
		UPDATE messages SET set_aside = ? WHERE id IN (
			SELECT id FROM written WHERE asked_by > ?
				AND asked_by < COALESCE((SELECT MIN(id) FROM messages WHERE job_id = ? AND role = ? AND id > ?), asked_by + 1)
		)`,
		RoleAgent, jobID, RoleOwner, messageID, replyID, messageID, jobID, RoleOwner, messageID)
	return err
}

func refuseWhenBusy(ctx context.Context, tx *sql.Tx, jobID int64) error {
	var busy bool
	err := tx.QueryRowContext(ctx,
		"SELECT status IN (?, ?) OR (status = ? AND EXISTS (SELECT 1 FROM checks WHERE job_id = jobs.id AND pending = 1)) FROM jobs WHERE id = ?",
		StatusQueued, StatusRunning, StatusWaiting, jobID).Scan(&busy)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrJobMissing
	}
	if err != nil {
		return err
	}
	if busy {
		return ErrJobBusy
	}
	return nil
}

func lastOwnerMessage(ctx context.Context, tx *sql.Tx, jobID int64) (id int64, err error) {
	err = tx.QueryRowContext(ctx, "SELECT MAX(id) FROM messages WHERE job_id = ? AND role = ?", jobID, RoleOwner).Scan(&id)
	return id, err
}
