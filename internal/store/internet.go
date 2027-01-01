package store

import (
	"context"
	"fmt"

	"github.com/aaronburt/jamjar/internal/internet"
)

func (s *Store) Internet(ctx context.Context, jobID int64) (internet.Access, error) {
	job, found, err := s.FindJob(ctx, jobID)
	if err != nil {
		return internet.Access{}, err
	}
	if !found || !job.Commands {
		return internet.Access{Level: internet.Offline}, nil
	}
	return internet.Access{Level: job.Internet, Sites: job.OpenedSites}, nil
}

func (s *Store) OpenSite(ctx context.Context, jobID int64, site string) (opened bool, err error) {
	result, err := s.db.ExecContext(ctx,
		"UPDATE jobs SET opened_sites = trim(opened_sites || ' ' || ?) WHERE id = ? AND internet = ?",
		site, jobID, internet.Limited)
	if err != nil {
		return false, fmt.Errorf("open a site: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("open a site: %w", err)
	}
	return rows == 1, nil
}
