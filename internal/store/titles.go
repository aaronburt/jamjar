package store

import (
	"context"
	"fmt"
)

func (s *Store) ListJobsToTitle(ctx context.Context) ([]Job, error) {
	return s.readJobs(ctx, "SELECT "+jobColumns+` FROM jobs
		WHERE status NOT IN (?, ?) AND titled_through < (SELECT COALESCE(MAX(id), 0) FROM messages WHERE job_id = jobs.id)
		ORDER BY public_id DESC`, StatusQueued, StatusRunning)
}

func (s *Store) SetTitle(ctx context.Context, jobID int64, title, summary string, seenMessageID int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE jobs SET title = ?, summary = COALESCE(NULLIF(?, ''), summary), titled_through = ? WHERE id = ?", title, summary, seenMessageID, jobID)
	if err != nil {
		return fmt.Errorf("set title: %w", err)
	}
	return nil
}
