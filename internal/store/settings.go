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

type Settings interface {
	Setting(ctx context.Context, key string) (value string, set bool, err error)
}

type Limit struct {
	Setting string
	Start   int
	Least   int
	Most    int
}

var ReplyWait = Limit{Setting: "reply_wait_seconds", Start: 300, Least: 30, Most: 1800}

func (l Limit) In(ctx context.Context, settings Settings) (int, error) {
	value, set, err := settings.Setting(ctx, l.Setting)
	if err != nil || !set {
		return l.Start, err
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		return l.Start, fmt.Errorf("read setting %s: %w", l.Setting, err)
	}
	return number, nil
}

func (l Limit) Seconds(ctx context.Context, settings Settings) (time.Duration, error) {
	seconds, err := l.In(ctx, settings)
	return time.Duration(seconds) * time.Second, err
}

func (s *Store) Limit(ctx context.Context, limit Limit) (int, error) {
	return limit.In(ctx, s)
}
