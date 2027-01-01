package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const fileColumns = "id, message_id, name, size, delivered"

var ErrFileMissing = errors.New("an added file is no longer waiting to be sent")

type File struct {
	ID        string
	Name      string
	Size      int64
	Delivered bool
}

func (s *Store) AddFile(ctx context.Context, file File, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO files (id, name, size, created_at) VALUES (?, ?, ?, ?)",
		file.ID, file.Name, file.Size, formatTime(at)); err != nil {
		return fmt.Errorf("add file: %w", err)
	}
	return nil
}

func (s *Store) DeleteUnsentFile(ctx context.Context, id string) (bool, error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM files WHERE id = ? AND message_id IS NULL", id)
	if err != nil {
		return false, fmt.Errorf("delete unsent file: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete unsent file: %w", err)
	}
	return deleted > 0, nil
}

func (s *Store) DeleteUnsentFilesBefore(ctx context.Context, before time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM files WHERE message_id IS NULL AND created_at < ?", formatTime(before)); err != nil {
		return fmt.Errorf("delete old unsent files: %w", err)
	}
	return nil
}

func (s *Store) WaitingFiles(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM files WHERE delivered = 0")
	if err != nil {
		return nil, fmt.Errorf("list waiting files: %w", err)
	}
	defer rows.Close()
	waiting := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list waiting files: %w", err)
		}
		waiting[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list waiting files: %w", err)
	}
	return waiting, nil
}

func (s *Store) FileDelivered(ctx context.Context, id, name string) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE files SET delivered = 1, name = ? WHERE id = ?", name, id); err != nil {
		return fmt.Errorf("mark file delivered: %w", err)
	}
	return nil
}

func (s *Store) jobFiles(ctx context.Context, jobID int64) (map[int64][]File, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+fileColumns+" FROM files WHERE message_id IN (SELECT id FROM messages WHERE job_id = ?) ORDER BY message_id, place", jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := map[int64][]File{}
	for rows.Next() {
		file, messageID, err := scanFile(rows.Scan)
		if err != nil {
			return nil, err
		}
		files[messageID] = append(files[messageID], file)
	}
	return files, rows.Err()
}

func attachFiles(ctx context.Context, tx *sql.Tx, messageID int64, ids []string) ([]File, error) {
	files := make([]File, 0, len(ids))
	for place, id := range ids {
		file, _, err := scanFile(tx.QueryRowContext(ctx,
			"UPDATE files SET message_id = ?, place = ? WHERE id = ? AND message_id IS NULL RETURNING "+fileColumns, messageID, place, id).Scan)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFileMissing
		}
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		return nil, nil
	}
	return files, nil
}

func scanFile(scan func(dest ...any) error) (file File, messageID int64, err error) {
	err = scan(&file.ID, &messageID, &file.Name, &file.Size, &file.Delivered)
	return file, messageID, err
}
