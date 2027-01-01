package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
)

func (s *Store) Setting(ctx context.Context, key string) (value string, set bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read setting %s: %w", key, err)
	}
	return value, true, nil
}

func (s *Store) SetSetting(ctx context.Context, key, value string, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, formatTime(at))
	if err != nil {
		return fmt.Errorf("store setting %s: %w", key, err)
	}
	return nil
}

type Limit struct {
	Setting string
	Start   int
	Least   int
	Most    int
}

func (s *Store) Limit(ctx context.Context, limit Limit) (int, error) {
	return s.NumberSetting(ctx, limit.Setting, limit.Start)
}

func (s *Store) NumberSetting(ctx context.Context, key string, unset int) (int, error) {
	value, set, err := s.Setting(ctx, key)
	if err != nil || !set {
		return unset, err
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		return unset, fmt.Errorf("read setting %s: %w", key, err)
	}
	return number, nil
}
