package thinking

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rows = `{
	"opencode-go/Deep-Pro": {"provider": "opencode-go", "supports_reasoning": true, "reasoning_effort_levels": ["max", "high", "<script>"]},
	"opencode-go/deep-flash": {"provider": "opencode-go", "supports_reasoning": true, "max_output_tokens": 5},
	"opencode-go/plain": {"provider": "opencode-go", "supports_reasoning": false},
	"opencode-go/silent": {"provider": "opencode-go"},
	"opencode-go/<b>bad</b>": {"provider": "opencode-go", "supports_reasoning": true},
	"opencode-go/broken": {"provider": "opencode-go", "supports_reasoning": "yes"},
	"gpt": {"provider": "openai", "supports_reasoning": true, "reasoning_effort_levels": ["none", "low"], "default_reasoning_effort": "none"},
	"openai/gpt": {"provider": "openai", "supports_reasoning": true},
	"claude": {"provider": "anthropic", "supports_reasoning": true, "reasoning_effort_levels": ["low"], "supports_reasoning_disable": true, "default_reasoning_effort": "hello"},
	"claude-always": {"provider": "anthropic", "supports_reasoning": true, "reasoning_effort_levels": ["none", "low"], "supports_reasoning_disable": false},
	"fireworks_ai/accounts/fireworks/models/glm": {"provider": "fireworks_ai", "supports_reasoning": true, "reasoning_effort_levels": ["none", "low"], "reasoning_effort_renames": {"none": "low"}},
	"elsewhere/model": {"provider": "elsewhere", "supports_reasoning": true}
}`

var supported = []string{"opencode-go", "openai", "anthropic", "fireworks"}

func trimmed(t *testing.T) List {
	t.Helper()
	list, err := Trim(strings.NewReader(rows), supported)
	require.NoError(t, err)
	return list
}

func TestTrimKeepsOnlyKnownThinkingFactsOfSupportedProviders(t *testing.T) {
	list := trimmed(t)

	assert.Equal(t, map[string]map[string]Model{
		"opencode-go": {"deep-pro": {Levels: []string{High, Max}}, "deep-flash": {}},
		"openai":      {"gpt": {Levels: []string{Low}, Off: true, Default: Off}},
		"anthropic":   {"claude": {Levels: []string{Low}, Off: true}, "claude-always": {Levels: []string{Low}}},
		"fireworks":   {"accounts/fireworks/models/glm": {Levels: []string{Low}}},
	}, list.Providers)
	assert.Equal(t, Hash([]byte(rows)), list.SourceHash)
}

func TestTrimRefusesWhatIsNotAListOfModels(t *testing.T) {
	for _, source := range []string{``, `<html>`, `[1]`} {
		_, err := Trim(strings.NewReader(source), supported)
		assert.Error(t, err, source)
	}
	_, err := Trim(strings.NewReader(strings.Repeat(" ", maxSource+1)), supported)
	assert.ErrorContains(t, err, "over 64 MB")
}

func TestAWrittenListReadsBackTheSame(t *testing.T) {
	list := trimmed(t)
	file, err := list.Write()
	require.NoError(t, err)

	read, err := Read(file, Hash(file)+"  list.json\n")

	require.NoError(t, err)
	assert.Equal(t, list, read)
}

func TestReadRefusesAListThatWasChangedOrIsNotUsable(t *testing.T) {
	file, err := trimmed(t).Write()
	require.NoError(t, err)
	_, err = Read(append(file, ' '), Hash(file))
	require.ErrorIs(t, err, ErrHash)

	for _, broken := range []string{
		`{"providers":{"openai":{"gpt":{"levels":["loud"]}}}}`,
		`{"providers":{"openai":{"gpt":{"levels":["high","low"]}}}}`,
		`{"providers":{"openai":{"gpt":{"levels":["none"]}}}}`,
		`{"providers":{"openai":{"gpt":{"default":"loud"}}}}`,
		`{"providers":{"openai":{"<b>":{}}}}`,
		`{"providers":{"openai":{"gpt":{"script":"x"}}}}`,
		`not json`,
	} {
		_, err := Read([]byte(broken), Hash([]byte(broken)))
		assert.Error(t, err, broken)
	}
}

func TestAListThatIsTooSmallOrShrankIsNotTrusted(t *testing.T) {
	sized := func(size int) List {
		models := map[string]Model{}
		for len(models) < size {
			models["m"+strings.Repeat("x", len(models)%150)+string(rune('a'+len(models)%26))+strings.Repeat("y", len(models)/150)] = Model{}
		}
		return List{SourceHash: "x", Providers: map[string]map[string]Model{"openai": models}}
	}
	require.Error(t, sized(fewestKept-1).CheckAgainst(List{}))
	require.NoError(t, sized(fewestKept).CheckAgainst(List{}))
	require.Error(t, sized(fewestKept).CheckAgainst(sized(fewestKept*2+1)))
}

func TestChoiceAssumesThreeLevelsWhenNoneAreListed(t *testing.T) {
	assert.Equal(t, Choice{Levels: []string{Low, Medium, High}}, Model{}.Choice())
	assert.Equal(t, Choice{Levels: []string{Off, High, Max}, Default: High}, Model{Levels: []string{High, Max}, Off: true, Default: High}.Choice())
}

func TestThePackedListMatchesItsHashAndKnowsModelsOnOpenCodeGo(t *testing.T) {
	list, err := Load()
	require.NoError(t, err)
	require.NoError(t, list.CheckAgainst(List{}))
	assert.NotEmpty(t, list.Providers["opencode-go"])
}

func TestAModelThatIsNotListedIsNotFound(t *testing.T) {
	list := trimmed(t)
	_, listed := list.Find("opencode-go", "deep-pro")
	assert.True(t, listed)
	_, listed = list.Find("opencode-go", "no-such-model")
	assert.False(t, listed)
}
