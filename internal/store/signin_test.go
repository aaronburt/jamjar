package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var noon = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func sessionAt(idHash string, created time.Time) Session {
	return Session{IDHash: idHash, CreatedAt: created, LastUsedAt: created, ExpiresAt: created.Add(24 * time.Hour), UserAgent: "test browser"}
}

func TestOwnerPasswordIsUnsetOnAFreshDatabase(t *testing.T) {
	s, _ := openTemp(t)

	_, set, err := s.OwnerPasswordHash(context.Background())

	require.NoError(t, err)
	assert.False(t, set)
}

func TestCreateOwnerPasswordWorksOnlyOnce(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	first, err := s.CreateOwnerPassword(ctx, "first hash", noon)
	require.NoError(t, err)
	second, err := s.CreateOwnerPassword(ctx, "second hash", noon)
	require.NoError(t, err)

	hash, set, err := s.OwnerPasswordHash(ctx)
	require.NoError(t, err)
	assert.True(t, first)
	assert.False(t, second)
	assert.True(t, set)
	assert.Equal(t, "first hash", hash)
}

func TestReplaceOwnerPasswordChangesTheStoredHash(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	_, err := s.CreateOwnerPassword(ctx, "first hash", noon)
	require.NoError(t, err)

	require.NoError(t, s.ReplaceOwnerPassword(ctx, "second hash", noon.Add(time.Hour)))

	hash, _, err := s.OwnerPasswordHash(ctx)
	require.NoError(t, err)
	assert.Equal(t, "second hash", hash)
}

func TestReplaceOwnerPasswordFailsWhenNoneIsSet(t *testing.T) {
	s, _ := openTemp(t)

	err := s.ReplaceOwnerPassword(context.Background(), "hash", noon)

	require.Error(t, err)
}

func TestSessionsAreStoredAndFoundByTheirHash(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	require.NoError(t, s.CreateSession(ctx, sessionAt("aaa", noon)))

	found, ok, err := s.FindSession(ctx, "aaa")
	require.NoError(t, err)
	_, missing, err := s.FindSession(ctx, "bbb")
	require.NoError(t, err)

	assert.True(t, ok)
	assert.False(t, missing)
	assert.Equal(t, sessionAt("aaa", noon), found)
}

func TestTouchSessionMovesOnlyLastUsed(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	require.NoError(t, s.CreateSession(ctx, sessionAt("aaa", noon)))

	require.NoError(t, s.TouchSession(ctx, "aaa", noon.Add(time.Hour)))

	found, _, err := s.FindSession(ctx, "aaa")
	require.NoError(t, err)
	assert.Equal(t, noon.Add(time.Hour), found.LastUsedAt)
	assert.Equal(t, noon.Add(24*time.Hour), found.ExpiresAt)
}

func TestDeleteSessionRemovesOnlyThatSession(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	require.NoError(t, s.CreateSession(ctx, sessionAt("aaa", noon)))
	require.NoError(t, s.CreateSession(ctx, sessionAt("bbb", noon)))

	require.NoError(t, s.DeleteSession(ctx, "aaa"))

	_, gone, err := s.FindSession(ctx, "aaa")
	require.NoError(t, err)
	_, kept, err := s.FindSession(ctx, "bbb")
	require.NoError(t, err)
	assert.False(t, gone)
	assert.True(t, kept)
}

func TestDeleteOtherSessionsKeepsOnlyTheNamedOne(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	for _, idHash := range []string{"aaa", "bbb", "ccc"} {
		require.NoError(t, s.CreateSession(ctx, sessionAt(idHash, noon)))
	}

	require.NoError(t, s.DeleteOtherSessions(ctx, "bbb"))

	for idHash, wanted := range map[string]bool{"aaa": false, "bbb": true, "ccc": false} {
		_, ok, err := s.FindSession(ctx, idHash)
		require.NoError(t, err)
		assert.Equal(t, wanted, ok, idHash)
	}
}

func TestDeleteExpiredSessionsRemovesThoseAtOrPastTheirEnd(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	require.NoError(t, s.CreateSession(ctx, sessionAt("old", noon.Add(-24*time.Hour))))
	require.NoError(t, s.CreateSession(ctx, sessionAt("new", noon.Add(-23*time.Hour))))

	require.NoError(t, s.DeleteExpiredSessions(ctx, noon))

	_, old, err := s.FindSession(ctx, "old")
	require.NoError(t, err)
	_, fresh, err := s.FindSession(ctx, "new")
	require.NoError(t, err)
	assert.False(t, old)
	assert.True(t, fresh)
}
