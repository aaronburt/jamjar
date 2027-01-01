package store

import (
	"context"
	"database/sql"
	"fmt"
)

func (s *Store) DeleteJob(ctx context.Context, jobID int64) (waitingFiles []string, found bool, err error) {
	err = s.inTransaction(ctx, func(tx *sql.Tx) error {
		if _, found, err = findJob(ctx, tx, jobID); err != nil || !found {
			return err
		}
		if waitingFiles, err = undeliveredFiles(ctx, tx, jobID); err != nil {
			return err
		}
		for _, statement := range []string{
			"UPDATE notes SET chat_deleted = 1 WHERE job_id = ?",
			"INSERT INTO folders_to_remove (job_id) VALUES (?)",
			"DELETE FROM jobs WHERE id = ?",
		} {
			if _, err := tx.ExecContext(ctx, statement, jobID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("delete job: %w", err)
	}
	return waitingFiles, found, nil
}

func undeliveredFiles(ctx context.Context, tx *sql.Tx, jobID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT id FROM files WHERE delivered = 0 AND message_id IN (SELECT id FROM messages WHERE job_id = ?) ORDER BY id", jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) FoldersToRemove(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT job_id FROM folders_to_remove ORDER BY job_id")
	if err != nil {
		return nil, fmt.Errorf("list folders to remove: %w", err)
	}
	defer rows.Close()
	var jobIDs []int64
	for rows.Next() {
		var jobID int64
		if err := rows.Scan(&jobID); err != nil {
			return nil, fmt.Errorf("list folders to remove: %w", err)
		}
		jobIDs = append(jobIDs, jobID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list folders to remove: %w", err)
	}
	return jobIDs, nil
}

func (s *Store) FolderRemoved(ctx context.Context, jobID int64) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM folders_to_remove WHERE job_id = ?", jobID); err != nil {
		return fmt.Errorf("note a removed folder: %w", err)
	}
	return nil
}
