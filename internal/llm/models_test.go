package llm

import (
	"context"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func answering(status int, body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func listedBy(t *testing.T, name, body string) ([]string, *standIn) {
	t.Helper()
	provider := newStandIn(t)
	provider.reply = answering(http.StatusOK, body)
	settings := Provider{APIKey: "key-for-" + name, BaseURL: provider.server.URL}
	if slices.Contains(onTheOwnersMachines, name) {
		settings = Provider{BaseURL: provider.server.URL}
	}
	models, err := newClient(t, map[string]Provider{name: settings}).Models(context.Background(), name)
	require.NoError(t, err)
	return models, provider
}

func TestModelsListsAProvidersModelsInOrderByTheirOwnNames(t *testing.T) {
	for _, name := range []string{"openai", "opencode-go", "deepseek", "groq", "mistral", "ollama", "vllm", "sgl", "openrouter"} {
		t.Run(name, func(t *testing.T) {
			models, provider := listedBy(t, name, `{"object":"list","data":[{"id":"org/zeta"},{"id":"Beta"},{"id":"alpha"}]}`)

			assert.Equal(t, []string{"alpha", "Beta", "org/zeta"}, models)
			requests := provider.requests()
			require.NotEmpty(t, requests)
			if !slices.Contains(onTheOwnersMachines, name) {
				assert.Contains(t, requests[0].key, "key-for-"+name)
			}
		})
	}
}

func TestModelsLeavesOutWhatTheProviderSaysCannotChatOrUseTools(t *testing.T) {
	models, _ := listedBy(t, "gemini", `{"models":[
		{"name":"models/chats","supportedGenerationMethods":["generateContent","countTokens"]},
		{"name":"models/embeds","supportedGenerationMethods":["embedContent"]}]}`)
	assert.Equal(t, []string{"chats"}, models)

	models, _ = listedBy(t, "cohere", `{"models":[
		{"name":"chats","endpoints":["chat","generate"]},
		{"name":"embeds","endpoints":["embed"]}]}`)
	assert.Equal(t, []string{"chats"}, models)

	models, _ = listedBy(t, "openrouter", `{"data":[
		{"id":"org/tools","supported_parameters":["temperature","tools"],"architecture":{"output_modalities":["text"]}},
		{"id":"org/no-tools","supported_parameters":["temperature"]},
		{"id":"org/draws","supported_parameters":["tools"],"architecture":{"output_modalities":["image"]}},
		{"id":"org/says-nothing"}]}`)
	assert.Equal(t, []string{"org/says-nothing", "org/tools"}, models)
}

func TestModelsIsEmptyForAProviderThatHasNoList(t *testing.T) {
	for _, name := range []string{"fireworks", "byteplus"} {
		models, provider := listedBy(t, name, `{}`)
		assert.Empty(t, models, name)
		assert.Empty(t, provider.requests(), name)
	}
}

func TestModelsReportsARefusalAndAProviderThatIsNotTurnedOn(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = answering(http.StatusUnauthorized, `{"error":{"message":"bad key"}}`)
	client := newClient(t, map[string]Provider{"openai": {APIKey: "a", BaseURL: provider.server.URL}})

	_, err := client.Models(context.Background(), "openai")
	require.ErrorContains(t, err, "bad key")

	_, err = client.Models(context.Background(), "gemini")
	require.ErrorIs(t, err, ErrProviderNotConfigured)
}

func TestEveryApprovedProviderHasANameForTheOwner(t *testing.T) {
	for name := range approvedSettingLines {
		assert.NotEmpty(t, DisplayName(name), name)
	}
	assert.Equal(t, "OpenCode Go", DisplayName("opencode-go"))
}
