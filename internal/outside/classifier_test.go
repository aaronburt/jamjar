package outside

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

type fakeSettings map[string]string

func (f fakeSettings) Setting(_ context.Context, key string) (string, bool, error) {
	value, set := f[key]
	return value, set, nil
}

func withModel(changed fakeSettings) fakeSettings {
	settings := fakeSettings{ModelSetting: "openai/small", llm.ThinkingSetting(ModelSetting): "low"}
	maps.Copy(settings, changed)
	return settings
}

type answered struct {
	text   string
	cutOff bool
	err    error
}

type fakeModel struct {
	answers  []answered
	requests []llm.Request
}

func (m *fakeModel) Stream(_ context.Context, request llm.Request) iter.Seq2[llm.Piece, error] {
	answer := m.answers[len(m.requests)]
	m.requests = append(m.requests, request)
	return func(yield func(llm.Piece, error) bool) {
		if answer.err != nil {
			yield(llm.Piece{}, answer.err)
			return
		}
		if yield(llm.Piece{Text: answer.text}, nil) {
			yield(llm.Piece{End: &llm.End{CutOff: answer.cutOff}}, nil)
		}
	}
}

var (
	quiet    = slog.New(slog.NewJSONHandler(io.Discard, nil))
	question = Question{
		Session: "jamjar-job-1", OwnerMessages: []string{"What is the weather?"}, Tool: "web_search",
		Arguments: json.RawMessage(`{"words":"weather"}`), StatedReason: "Find the forecast",
	}
)

func check(settings fakeSettings, answers ...answered) (Verdict, *fakeModel) {
	model := &fakeModel{answers: answers}
	return NewClassifier(model, withModel(settings), quiet).Check(context.Background(), question), model
}

func TestTheClassifierSeesTheOwnersWordsAndTheAgentsClaim(t *testing.T) {
	verdict, model := check(nil, answered{text: `{"verdict":"allow"}`})

	assert.Equal(t, Verdict{Verdict: store.VerdictAllowed}, verdict)
	require.Len(t, model.requests, 1)
	request := model.requests[0]
	assert.Equal(t, "openai/small", request.Model)
	assert.Equal(t, "low", request.Thinking)
	assert.Equal(t, "jamjar-job-1", request.Session)
	assert.Empty(t, request.Tools)
	require.Len(t, request.Messages, 1)
	assert.JSONEq(t, `{"owner_messages":["What is the weather?"],"tool":"web_search","arguments":{"words":"weather"},"stated_reason":"Find the forecast"}`, request.Messages[0].Text)
}

func TestARefusalCarriesItsGuidanceCutToLength(t *testing.T) {
	verdict, _ := check(nil, answered{text: "```json\n{\"verdict\":\"refuse\",\"guidance\":\"" + strings.Repeat("é", 400) + "\"}\n```"})

	assert.Equal(t, Verdict{Verdict: store.VerdictRefused, Note: strings.Repeat("é", 300)}, verdict)
}

func TestAnUnusableAnswerIsAskedForOnceMore(t *testing.T) {
	for name, bad := range map[string]answered{
		"unreachable":          {err: errors.New("no route")},
		"not a verdict":        {text: "Sure, go ahead"},
		"unknown verdict":      {text: `{"verdict":"maybe"}`},
		"refusal without help": {text: `{"verdict":"refuse"}`},
		"cut off":              {text: `{"verdict":"allow"}`, cutOff: true},
		"two answers":          {text: `{"verdict":"refuse","guidance":"No."}{"verdict":"allow"}`},
	} {
		t.Run(name, func(t *testing.T) {
			recovered, model := check(nil, bad, answered{text: `{"verdict":"allow"}`})
			assert.Equal(t, store.VerdictAllowed, recovered.Verdict)
			assert.Len(t, model.requests, 2)

			gaveUp, model := check(nil, bad, bad)
			assert.Equal(t, store.VerdictUnclear, gaveUp.Verdict)
			assert.NotEmpty(t, gaveUp.Note)
			assert.Len(t, model.requests, 2)
		})
	}
}

func TestStrictnessChangesTheRuleAndStartsBalanced(t *testing.T) {
	for setting, rule := range map[string]string{"": Balanced, Lenient: Lenient, Balanced: Balanced, Strict: Strict} {
		settings := fakeSettings{}
		if setting != "" {
			settings[StrictnessSetting] = setting
		}
		_, model := check(settings, answered{text: `{"verdict":"allow"}`})
		assert.Contains(t, model.requests[0].System, strictnessRules[rule].calls, setting)
	}
}

func systemFor(settings fakeSettings, anyTopic bool) string {
	model := &fakeModel{answers: []answered{{text: `{"verdict":"allow"}`}}}
	asked := question
	asked.AnyTopic = anyTopic
	NewClassifier(model, withModel(settings), quiet).Check(context.Background(), asked)
	return model.requests[0].System
}

func TestTheOwnersRulesFollowTheLevelAndThePrivateRuleFollowsThem(t *testing.T) {
	system := systemFor(fakeSettings{RelaxedSetting: "News sites", StrictSetting: "Shops"}, false)

	places := []int{}
	for _, part := range []string{strictnessRules[Balanced].calls, relaxedRule + "News sites", strictRule + "Shops", ownRulesWin, siteRule, privateRule} {
		require.Contains(t, system, part)
		places = append(places, strings.Index(system, part))
	}
	assert.IsIncreasing(t, places)
	assert.NotContains(t, systemFor(nil, false), ownRulesWin)
}

func TestAChatThatMayBrowseAnyTopicKeepsTheOwnersAndThePrivateRule(t *testing.T) {
	system := systemFor(fakeSettings{StrictnessSetting: Strict, StrictSetting: "Shops"}, true)

	assert.Contains(t, system, anyTopicRule)
	assert.Contains(t, system, strictRule+"Shops")
	assert.Contains(t, system, privateRule)
	assert.NotContains(t, system, strictnessRules[Strict].calls)
}

func TestCommandsAreNamedOnlyWhileTheyAreChecked(t *testing.T) {
	assert.Contains(t, systemFor(fakeSettings{CommandsSetting: SwitchOn}, false), strictnessRules[Balanced].callsAndCommands)
	assert.NotContains(t, systemFor(nil, false), "command")
}

func TestACommandSentForCheckingIsJudgedAsOneWhileTheSwitchIsOff(t *testing.T) {
	model := &fakeModel{answers: []answered{{text: `{"verdict":"allow"}`}}}

	verdict := NewClassifier(model, withModel(nil), quiet).Check(t.Context(), Question{Tool: CommandTool})

	assert.Equal(t, store.VerdictAllowed, verdict.Verdict)
	assert.Contains(t, model.requests[0].System, strictnessRules[Balanced].callsAndCommands)
}
