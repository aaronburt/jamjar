package secrets

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func vaultOf(t *testing.T, digit string) *Vault {
	t.Helper()
	vault, err := New(strings.Repeat(digit, masterKeyLength))
	require.NoError(t, err)
	return vault
}

func TestASealedSecretOpensAgainAndHidesItsText(t *testing.T) {
	first, second := vaultOf(t, "a").Seal("openai", "sk-secret"), vaultOf(t, "a").Seal("openai", "sk-secret")

	secret, err := vaultOf(t, "a").Open("openai", first)

	require.NoError(t, err)
	assert.Equal(t, "sk-secret", secret)
	assert.NotContains(t, string(first), "sk-secret")
	assert.NotEqual(t, first, second)
}

func TestASealedSecretOpensOnlyUnderItsOwnNameAndKeyAndUnchanged(t *testing.T) {
	sealed := vaultOf(t, "a").Seal("openai", "sk-secret")

	_, err := vaultOf(t, "b").Open("openai", sealed)
	require.Error(t, err)
	_, err = vaultOf(t, "a").Open("anthropic", sealed)
	require.Error(t, err)
	sealed[len(sealed)-1] ^= 1
	_, err = vaultOf(t, "a").Open("openai", sealed)
	require.Error(t, err)
	_, err = vaultOf(t, "a").Open("openai", nil)
	require.Error(t, err)
}

func TestAMasterKeyMustBe64HexCharacters(t *testing.T) {
	for _, key := range []string{"", "short", strings.Repeat("z", 64), strings.Repeat("a", 66)} {
		_, err := New(key)
		require.ErrorContains(t, err, KeyVariable, key)
	}
}
