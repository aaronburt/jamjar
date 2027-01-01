package auth

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const goodPassword = "correct horse battery"

func TestHashPasswordUsesTheAgreedArgon2idForm(t *testing.T) {
	encoded, err := HashPassword(goodPassword)

	require.NoError(t, err)
	parts := strings.Split(encoded, "$")
	require.Len(t, parts, 6)
	assert.Equal(t, "argon2id", parts[1])
	assert.Equal(t, "v=19", parts[2])
	assert.Equal(t, "m=19456,t=2,p=1", parts[3])
	assert.Len(t, parts[4], 22)
	assert.Len(t, parts[5], 43)
}

func TestHashPasswordSaltsEachHashDifferently(t *testing.T) {
	first, err := HashPassword(goodPassword)
	require.NoError(t, err)
	second, err := HashPassword(goodPassword)
	require.NoError(t, err)

	assert.NotEqual(t, first, second)
}

func TestVerifyPasswordAcceptsOnlyTheRightPassword(t *testing.T) {
	encoded, err := HashPassword(goodPassword)
	require.NoError(t, err)

	right, err := VerifyPassword(encoded, goodPassword)
	require.NoError(t, err)
	wrong, err := VerifyPassword(encoded, goodPassword+"!")
	require.NoError(t, err)

	assert.True(t, right)
	assert.False(t, wrong)
}

func TestVerifyPasswordFailsOnAMalformedStoredValue(t *testing.T) {
	_, err := VerifyPassword("not a stored password", goodPassword)

	require.Error(t, err)
}

func TestCheckPasswordLengthCountsCharacters(t *testing.T) {
	assert.ErrorIs(t, CheckPasswordLength(strings.Repeat("a", 14), 15), ErrPasswordTooShort)
	assert.NoError(t, CheckPasswordLength(strings.Repeat("a", 15), 15))
	assert.NoError(t, CheckPasswordLength(strings.Repeat("é", 15), 15))
	assert.NoError(t, CheckPasswordLength(strings.Repeat("a", 256), 15))
	assert.ErrorIs(t, CheckPasswordLength(strings.Repeat("a", 257), 15), ErrPasswordTooLong)
}
