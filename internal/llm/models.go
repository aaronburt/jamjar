package llm

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/maximhq/bifrost/core/schemas"
)

var displayNames = map[string]string{
	string(schemas.Anthropic):   "Anthropic",
	string(schemas.OpenAI):      "OpenAI",
	string(schemas.Gemini):      "Google Gemini",
	openCodeGo:                  "OpenCode Go",
	string(schemas.OpenRouter):  "OpenRouter",
	string(schemas.DeepSeek):    "DeepSeek",
	string(schemas.Mistral):     "Mistral",
	string(schemas.Groq):        "Groq",
	string(schemas.XAI):         "xAI",
	string(schemas.Cohere):      "Cohere",
	string(schemas.Cerebras):    "Cerebras",
	string(schemas.Fireworks):   "Fireworks",
	string(schemas.Perplexity):  "Perplexity",
	string(schemas.Nebius):      "Nebius",
	string(schemas.Parasail):    "Parasail",
	string(schemas.HuggingFace): "Hugging Face",
	string(schemas.Baseten):     "Baseten",
	string(schemas.BytePlus):    "BytePlus",
	string(schemas.MiniMax):     "MiniMax",
	string(schemas.Kimchi):      "Kimchi",
	string(schemas.Sarvam):      "Sarvam",
	string(schemas.Wafer):       "Wafer",
	string(schemas.Ollama):      "Ollama",
	string(schemas.VLLM):        "vLLM",
	string(schemas.SGL):         "SGLang",
}

var chatMethods = []string{"chat", "generateContent", string(schemas.ChatCompletionRequest)}

func DisplayName(provider string) string {
	return displayNames[provider]
}

func (c *Client) Models(ctx context.Context, provider string) ([]string, error) {
	if _, enabled := c.account.provider(provider); !enabled {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotConfigured, provider)
	}
	listed, failure := c.bifrost.ListModelsRequest(
		schemas.NewBifrostContext(ctx, schemas.NoDeadline),
		&schemas.BifrostListModelsRequest{Provider: schemas.ModelProvider(provider)},
	)
	if failure != nil {
		return nil, providerError(ctx, failure)
	}
	c.levels.list(provider, listed.Data)
	var models []string
	for _, model := range listed.Data {
		if canWorkOnJobs(model) {
			models = append(models, strings.TrimPrefix(model.ID, provider+"/"))
		}
	}
	slices.SortFunc(models, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
	})
	return slices.Compact(models), nil
}

func canWorkOnJobs(model schemas.Model) bool {
	chats := len(model.SupportedMethods) == 0 || slices.ContainsFunc(model.SupportedMethods, func(method string) bool {
		return slices.Contains(chatMethods, method)
	})
	usesTools := len(model.SupportedParameters) == 0 || slices.Contains(model.SupportedParameters, "tools")
	writes := model.Architecture == nil || len(model.Architecture.OutputModalities) == 0 || slices.Contains(model.Architecture.OutputModalities, "text")
	return chats && usesTools && writes
}
