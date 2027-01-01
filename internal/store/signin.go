package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const ownerRow = 1

type Session struct {
	IDHash     string
	CreatedAt  time.Time
	LastUsedAt time.Time
	ExpiresAt  time.Time
	UserAgent  string
}

func (s *Store) OwnerPasswordHash(ctx context.Context) (hash string, set bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT password_hash FROM owner WHERE rowid = ?", ownerRow).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read owner password: %w", err)
	}
	return hash, true, nil
}

func (s *Store) CreateOwnerPassword(ctx context.Context, hash string, at time.Time) (created bool, err error) {
	result, err := s.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO owner (rowid, password_hash, password_set_at) VALUES (?, ?, ?)",
		ownerRow, hash, formatTime(at))
	if err != nil {
		return false, fmt.Errorf("create owner password: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("create owner password: %w", err)
	}
	return rows == 1, nil
}

func (s *Store) ReplaceOwnerPassword(ctx context.Context, hash string, at time.Time) error {
	result, err := s.db.ExecContext(ctx,
		"UPDATE owner SET password_hash = ?, password_set_at = ? WHERE rowid = ?",
		hash, formatTime(at), ownerRow)
	if err != nil {
		return fmt.Errorf("replace owner password: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("replace owner password: %w", err)
	}
	if rows != 1 {
		return errors.New("replace owner password: no password is set")
	}
	return nil
}

func (s *Store) CreateSession(ctx context.Context, session Session) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO sessions (id_hash, created_at, last_used_at, expires_at, user_agent) VALUES (?, ?, ?, ?, ?)",
		session.IDHash, formatTime(session.CreatedAt), formatTime(session.LastUsedAt), formatTime(session.ExpiresAt), session.UserAgent)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *Store) FindSession(ctx context.Context, idHash string) (Session, bool, error) {
	session := Session{IDHash: idHash}
	var createdAt, lastUsedAt, expiresAt string
	err := s.db.QueryRowContext(ctx,
		"SELECT created_at, last_used_at, expires_at, user_agent FROM sessions WHERE id_hash = ?", idHash).
		Scan(&createdAt, &lastUsedAt, &expiresAt, &session.UserAgent)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("find session: %w", err)
	}
	for _, field := range []struct {
		stored string
		parsed *time.Time
	}{{createdAt, &session.CreatedAt}, {lastUsedAt, &session.LastUsedAt}, {expiresAt, &session.ExpiresAt}} {
		if *field.parsed, err = time.Parse(time.RFC3339, field.stored); err != nil {
			return Session{}, false, fmt.Errorf("find session: %w", err)
		}
	}
	return session, true, nil
}

func (s *Store) TouchSession(ctx context.Context, idHash string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE sessions SET last_used_at = ? WHERE id_hash = ?", formatTime(at), idHash); err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

func (s *Store) DeleteSession(ctx context.Context, idHash string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id_hash = ?", idHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Store) DeleteOtherSessions(ctx context.Context, keepIDHash string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id_hash <> ?", keepIDHash); err != nil {
		return fmt.Errorf("delete other sessions: %w", err)
	}
	return nil
}

func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", formatTime(now)); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}

func formatTime(at time.Time) string {
	return at.UTC().Format(time.RFC3339)
}
