package auth

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSessionTokenIsThirtyTwoRandomBytes(t *testing.T) {
	first, firstHash, err := NewSessionToken()
	require.NoError(t, err)
	second, secondHash, err := NewSessionToken()
	require.NoError(t, err)

	raw, err := base64.RawURLEncoding.DecodeString(first)
	require.NoError(t, err)
	assert.Len(t, raw, 32)
	assert.NotEqual(t, first, second)
	assert.NotEqual(t, firstHash, secondHash)
}

func TestSessionIDHashMatchesTheHashGivenWithTheToken(t *testing.T) {
	token, idHash, err := NewSessionToken()
	require.NoError(t, err)

	again, ok := SessionIDHash(token)

	assert.True(t, ok)
	assert.Equal(t, idHash, again)
	assert.Len(t, idHash, 64)
	assert.NotContains(t, idHash, token)
}

func TestSessionIDHashRefusesAnythingThatIsNotAToken(t *testing.T) {
	for _, value := range []string{"", "short", "not base64 !!", base64.RawURLEncoding.EncodeToString(make([]byte, 31))} {
		_, ok := SessionIDHash(value)
		assert.False(t, ok, value)
	}
}
