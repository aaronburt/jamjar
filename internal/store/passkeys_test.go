package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestThePasskeyOwnerIsRandomPerDatabaseAndStaysTheSame(t *testing.T) {
	first, _ := openTemp(t)
	second, _ := openTemp(t)

	one, err := first.PasskeyUserID(context.Background())
	require.NoError(t, err)
	again, err := first.PasskeyUserID(context.Background())
	require.NoError(t, err)
	other, err := second.PasskeyUserID(context.Background())
	require.NoError(t, err)

	assert.Len(t, one, 32)
	assert.Equal(t, one, again)
	assert.NotEqual(t, one, other)
}

func TestPasskeysAreKeptUsedAndDeleted(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	laptop := Passkey{ID: "laptop", Name: "Laptop", Credential: []byte(`{"count":0}`), CreatedAt: noon}
	phone := Passkey{ID: "phone", Name: "Phone", Credential: []byte(`{}`), CreatedAt: noon.Add(time.Minute)}
	require.NoError(t, s.AddPasskey(ctx, phone))
	require.NoError(t, s.AddPasskey(ctx, laptop))
	require.Error(t, s.AddPasskey(ctx, laptop))

	kept, err := s.Passkeys(ctx)
	require.NoError(t, err)
	assert.Equal(t, []Passkey{laptop, phone}, kept)

	used := noon.Add(time.Hour)
	found, err := s.UsePasskey(ctx, "laptop", []byte(`{"count":1}`), used)
	require.NoError(t, err)
	assert.True(t, found)
	found, err = s.DeletePasskey(ctx, "phone")
	require.NoError(t, err)
	assert.True(t, found)
	found, err = s.DeletePasskey(ctx, "phone")
	require.NoError(t, err)
	assert.False(t, found)

	laptop.Credential, laptop.LastUsedAt = []byte(`{"count":1}`), &used
	kept, err = s.Passkeys(ctx)
	require.NoError(t, err)
	assert.Equal(t, []Passkey{laptop}, kept)
}

func TestSessionsAreListedNewestFirstWithoutExpiredOnes(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	for id, created := range map[string]time.Time{"old": noon.Add(-24 * time.Hour), "morning": noon.Add(-3 * time.Hour), "now": noon} {
		require.NoError(t, s.CreateSession(ctx, sessionAt(id, created)))
	}

	sessions, err := s.Sessions(ctx, noon)

	require.NoError(t, err)
	assert.Equal(t, []Session{sessionAt("now", noon), sessionAt("morning", noon.Add(-3*time.Hour))}, sessions)
}
