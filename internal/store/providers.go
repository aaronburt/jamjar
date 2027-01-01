package store

import (
	"context"
	"fmt"
	"time"
)

func (s *Store) SealedProviders(ctx context.Context) (map[string][]byte, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, sealed FROM providers")
	if err != nil {
		return nil, fmt.Errorf("read providers: %w", err)
	}
	defer rows.Close()

	providers := map[string][]byte{}
	for rows.Next() {
		var id string
		var sealed []byte
		if err := rows.Scan(&id, &sealed); err != nil {
			return nil, fmt.Errorf("read providers: %w", err)
		}
		providers[id] = sealed
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read providers: %w", err)
	}
	return providers, nil
}

func (s *Store) SaveProvider(ctx context.Context, id string, sealed []byte, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO providers (id, sealed, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET sealed = excluded.sealed, updated_at = excluded.updated_at`,
		id, sealed, formatTime(at))
	if err != nil {
		return fmt.Errorf("store provider %s: %w", id, err)
	}
	return nil
}

func (s *Store) DeleteProvider(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM providers WHERE id = ?", id); err != nil {
		return fmt.Errorf("delete provider %s: %w", id, err)
	}
	return nil
}
