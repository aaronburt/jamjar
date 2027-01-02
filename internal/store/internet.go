package store

import (
	"context"
	"fmt"

	"github.com/aaronburt/jamjar/internal/internet"
)

const (
	WebAccessSetting = "web_access"
	SwitchOff        = "off"
)

func (s *Store) Internet(ctx context.Context, jobID int64) (internet.Access, error) {
	job, found, err := s.FindJob(ctx, jobID)
	if err != nil {
		return internet.Access{}, err
	}
	if !found || !job.Commands {
		return internet.Access{Level: internet.Offline}, nil
	}
	access := internet.Access{Level: job.Internet}
	switched, _, err := s.Setting(ctx, WebAccessSetting)
	if err != nil {
		return internet.Access{}, err
	}
	if job.Web && switched != SwitchOff {
		access.Sites = job.OpenedSites
	}
	return access, nil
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
