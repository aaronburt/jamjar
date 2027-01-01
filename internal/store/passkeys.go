package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Passkey struct {
	ID         string
	Name       string
	Credential []byte
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

func (s *Store) PasskeyUserID(ctx context.Context) ([]byte, error) {
	var id []byte
	if err := s.db.QueryRowContext(ctx, "SELECT user_id FROM passkey_owner WHERE rowid = ?", ownerRow).Scan(&id); err != nil {
		return nil, fmt.Errorf("read passkey owner: %w", err)
	}
	return id, nil
}

func (s *Store) Passkeys(ctx context.Context) ([]Passkey, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, credential, created_at, last_used_at FROM passkeys ORDER BY created_at, id")
	if err != nil {
		return nil, fmt.Errorf("read passkeys: %w", err)
	}
	defer rows.Close()

	passkeys := []Passkey{}
	for rows.Next() {
		var passkey Passkey
		var createdAt string
		var lastUsedAt sql.NullString
		if err := rows.Scan(&passkey.ID, &passkey.Name, &passkey.Credential, &createdAt, &lastUsedAt); err != nil {
			return nil, fmt.Errorf("read passkeys: %w", err)
		}
		if passkey.CreatedAt, err = time.Parse(time.RFC3339, createdAt); err != nil {
			return nil, fmt.Errorf("read passkeys: %w", err)
		}
		if lastUsedAt.Valid {
			used, err := time.Parse(time.RFC3339, lastUsedAt.String)
			if err != nil {
				return nil, fmt.Errorf("read passkeys: %w", err)
			}
			passkey.LastUsedAt = &used
		}
		passkeys = append(passkeys, passkey)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read passkeys: %w", err)
	}
	return passkeys, nil
}

func (s *Store) AddPasskey(ctx context.Context, passkey Passkey) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO passkeys (id, name, credential, created_at) VALUES (?, ?, ?, ?)",
		passkey.ID, passkey.Name, string(passkey.Credential), formatTime(passkey.CreatedAt))
	if err != nil {
		return fmt.Errorf("add passkey: %w", err)
	}
	return nil
}

func (s *Store) UsePasskey(ctx context.Context, id string, credential []byte, at time.Time) (found bool, err error) {
	result, err := s.db.ExecContext(ctx,
		"UPDATE passkeys SET credential = ?, last_used_at = ? WHERE id = ?", string(credential), formatTime(at), id)
	return oneRow(result, err, "use passkey")
}

func (s *Store) DeletePasskey(ctx context.Context, id string) (found bool, err error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM passkeys WHERE id = ?", id)
	return oneRow(result, err, "delete passkey")
}

func oneRow(result sql.Result, err error, doing string) (bool, error) {
	if err != nil {
		return false, fmt.Errorf("%s: %w", doing, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("%s: %w", doing, err)
	}
	return rows == 1, nil
}
