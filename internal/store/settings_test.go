package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestASettingIsUnsetUntilStored(t *testing.T) {
	s, _ := openTemp(t)

	_, set, err := s.Setting(context.Background(), "default_model")

	require.NoError(t, err)
	assert.False(t, set)
}

func TestSetSettingStoresAndReplacesAValue(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	require.NoError(t, s.SetSetting(ctx, "default_model", "openai/first", noon))
	require.NoError(t, s.SetSetting(ctx, "default_model", "openai/second", noon.Add(time.Hour)))

	value, set, err := s.Setting(ctx, "default_model")
	require.NoError(t, err)
	assert.True(t, set)
	assert.Equal(t, "openai/second", value)
	var updatedAt string
	require.NoError(t, s.db.QueryRow("SELECT updated_at FROM settings WHERE key = 'default_model'").Scan(&updatedAt))
	assert.Equal(t, "2027-01-01T13:00:00Z", updatedAt)
}
