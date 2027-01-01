package store

import (
	"context"
	"fmt"
)

type JobSummary struct {
	JobID   int64
	Title   string
	Summary string
	Status  string
}

func (s *Store) RecentJobSummaries(ctx context.Context, limit int) ([]JobSummary, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, title, summary, status FROM jobs ORDER BY updated_at DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("list job summaries: %w", err)
	}
	defer rows.Close()

	summaries := []JobSummary{}
	for rows.Next() {
		var summary JobSummary
		if err := rows.Scan(&summary.JobID, &summary.Title, &summary.Summary, &summary.Status); err != nil {
			return nil, fmt.Errorf("list job summaries: %w", err)
		}
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list job summaries: %w", err)
	}
	return summaries, nil
}
