package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var shippedMigrations = []string{"001_init.sql", "002_sign_in.sql", "003_jobs.sql", "004_settings.sql", "005_agent_loop.sql", "006_job_colour.sql", "007_checks.sql", "008_providers.sql", "009_passkeys.sql", "010_chat_ids.sql", "011_chat_controls.sql", "012_chat_permissions.sql", "013_chat_titles.sql", "014_notes.sql", "015_chat_summaries.sql", "016_chat_thinking.sql", "017_deleted_chats.sql", "018_chat_internet.sql", "019_replies.sql"}

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "jamjar.db")
	s, err := Open(context.Background(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func TestOpenAppliesTheFirstMigration(t *testing.T) {
	s, _ := openTemp(t)

	applied, err := s.AppliedMigrations(context.Background())

	require.NoError(t, err)
	assert.Equal(t, shippedMigrations, applied)
}

func TestOpenTwiceAppliesEachMigrationOnce(t *testing.T) {
	first, path := openTemp(t)
	require.NoError(t, first.Close())

	second, err := Open(context.Background(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = second.Close() })

	applied, err := second.AppliedMigrations(context.Background())
	require.NoError(t, err)
	assert.Equal(t, shippedMigrations, applied)
}

func TestOpenUsesWriteAheadModeAndEnforcesForeignKeys(t *testing.T) {
	s, _ := openTemp(t)

	var journalMode string
	require.NoError(t, s.db.QueryRow("PRAGMA journal_mode").Scan(&journalMode))
	var foreignKeys int
	require.NoError(t, s.db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys))

	assert.Equal(t, "wal", journalMode)
	assert.Equal(t, 1, foreignKeys)
}

func TestOpenFailsWhenTheFolderDoesNotExist(t *testing.T) {
	_, err := Open(context.Background(), filepath.Join(t.TempDir(), "missing", "jamjar.db"))

	require.Error(t, err)
}

func TestMigrateAppliesNewFilesInNameOrder(t *testing.T) {
	s, _ := openTemp(t)
	files := fstest.MapFS{
		"migrations/001_init.sql":   {Data: []byte("CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at TEXT NOT NULL);")},
		"migrations/902_second.sql": {Data: []byte("ALTER TABLE first ADD COLUMN note TEXT;")},
		"migrations/901_first.sql":  {Data: []byte("CREATE TABLE first (id INTEGER PRIMARY KEY);")},
	}

	require.NoError(t, migrate(context.Background(), s.db, files))

	applied, err := s.AppliedMigrations(context.Background())
	require.NoError(t, err)
	assert.Equal(t, append(slices.Clone(shippedMigrations), "901_first.sql", "902_second.sql"), applied)
}

func TestMigrateNamesTheFailingFileAndLeavesItUnrecorded(t *testing.T) {
	s, _ := openTemp(t)
	files := fstest.MapFS{
		"migrations/901_broken.sql": {Data: []byte("CREATE TABLE half (id INTEGER PRIMARY KEY); THIS IS NOT SQL;")},
	}

	err := migrate(context.Background(), s.db, files)

	require.ErrorContains(t, err, "901_broken.sql")
	applied, listErr := s.AppliedMigrations(context.Background())
	require.NoError(t, listErr)
	assert.Equal(t, shippedMigrations, applied)
	var tables int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name = 'half'").Scan(&tables))
	assert.Equal(t, 0, tables)
}
