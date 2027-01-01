package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/thinking"
)

func newThinkingClient(t *testing.T, providers map[string]Provider) *Client {
	t.Helper()
	client := newClient(t, providers)
	client.levels.packed = thinking.List{Providers: map[string]map[string]thinking.Model{
		"opencode-go": {
			"deepseek-v4-pro":   {Levels: []string{thinking.High, thinking.Max}},
			"deepseek-v4-flash": {},
			"kimi-k3":           {Levels: []string{thinking.Low, thinking.Medium, thinking.High, thinking.Max}},
		},
		"openai":     {"gpt-5.2": {Levels: []string{thinking.Low, thinking.XHigh}, Off: true}},
		"deepseek":   {"deepseek-v4-flash": {}},
		"groq":       {"qwen/qwen3-32b": {}},
		"mistral":    {"magistral-medium-2509": {}},
		"openrouter": {"org/thinker": {Levels: []string{thinking.Max}}},
	}}
	return client
}

func choiceOf(t *testing.T, client *Client, model string) thinking.Choice {
	t.Helper()
	choice, err := client.Thinking(context.Background(), model)
	require.NoError(t, err)
	return choice
}

func TestThinkingAnswersFromThePackedListAndAssumesThreeLevels(t *testing.T) {
	client := newThinkingClient(t, nil)

	assert.Equal(t, []string{"high", "max"}, choiceOf(t, client, "opencode-go/deepseek-v4-pro").Levels)
	assert.Equal(t, []string{"low", "medium", "high"}, choiceOf(t, client, "opencode-go/deepseek-v4-flash").Levels)
	assert.Empty(t, choiceOf(t, client, "opencode-go/no-such-model").Levels)
	assert.Empty(t, choiceOf(t, client, "no-provider").Levels)
}

func TestThinkingPrefersWhatOpenRouterSaysAndAsksItOnce(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = answering(http.StatusOK, `{"data":[
		{"id":"org/thinker","reasoning":{"mandatory":false,"supported_efforts":["max","low","loud"],"default_effort":"low"}},
		{"id":"org/plain"}]}`)
	client := newThinkingClient(t, map[string]Provider{"openrouter": {APIKey: "a", BaseURL: provider.server.URL}})

	assert.Equal(t, thinking.Choice{Levels: []string{"none", "low", "max"}, Default: "low"}, choiceOf(t, client, "openrouter/org/thinker"))
	asked := len(provider.requests())
	assert.Empty(t, choiceOf(t, client, "openrouter/org/plain").Levels)
	assert.Len(t, provider.requests(), asked)
}

func TestThinkingReportsWhenOpenRoutersListFails(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = answering(http.StatusUnauthorized, `{"error":{"message":"bad key"}}`)
	client := newThinkingClient(t, map[string]Provider{"openrouter": {APIKey: "a", BaseURL: provider.server.URL}})

	_, err := client.Thinking(context.Background(), "openrouter/org/thinker")

	assert.Error(t, err)
}

func TestStreamSendsTheChosenLevelUnchanged(t *testing.T) {
	for _, tried := range []struct{ provider, model, level string }{
		{"opencode-go", "deepseek-v4-pro", "max"},
		{"opencode-go", "kimi-k3", "max"},
		{"openai", "gpt-5.2", "none"},
		{"deepseek", "deepseek-v4-flash", "low"},
		{"groq", "qwen/qwen3-32b", "high"},
		{"mistral", "magistral-medium-2509", "low"},
		{"openrouter", "org/thinker", "max"},
	} {
		t.Run(tried.provider+" "+tried.model, func(t *testing.T) {
			provider := newStandIn(t)
			client := newThinkingClient(t, map[string]Provider{tried.provider: {APIKey: "a", BaseURL: provider.server.URL}})
			request := Request{Model: tried.provider + "/" + tried.model, Patience: time.Minute, Messages: []Message{{Role: RoleUser, Text: "Say hello"}}}
			_, _, err := finish(t, client, request)
			require.NoError(t, err)
			request.Thinking = tried.level
			_, _, err = finish(t, client, request)
			require.NoError(t, err)

			requests := provider.requests()
			assert.NotContains(t, requests[0].body, "reasoning")
			last := requests[len(requests)-1].body
			assert.Equal(t, tried.level, sentLevel(t, last), last)
		})
	}
}

func TestStreamLeavesOutALevelTheModelNoLongerTakes(t *testing.T) {
	provider := newStandIn(t)
	client := newThinkingClient(t, map[string]Provider{"opencode-go": {APIKey: "a", BaseURL: provider.server.URL}})
	_, _, err := finish(t, client, Request{Model: "opencode-go/deepseek-v4-pro", Thinking: "low", Patience: time.Minute, Messages: []Message{{Role: RoleUser, Text: "Say hello"}}})
	require.NoError(t, err)
	assert.Empty(t, sentLevel(t, provider.requests()[0].body))
}

func sentLevel(t *testing.T, body string) string {
	t.Helper()
	var sent struct {
		Flat   string `json:"reasoning_effort"`
		Nested struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
	}
	require.NoError(t, json.NewDecoder(strings.NewReader(body)).Decode(&sent))
	return sent.Flat + sent.Nested.Effort
}
