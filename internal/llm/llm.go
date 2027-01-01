package llm

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"slices"
	"strings"

	bifrost "github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

var (
	ErrProviderNotConfigured = errors.New("model provider has no key in the settings file")
	ErrModelName             = errors.New("model must be named provider/model")

	keyVariables = map[string]string{
		string(schemas.Anthropic): "ANTHROPIC_API_KEY",
		string(schemas.OpenAI):    "OPENAI_API_KEY",
		string(schemas.Gemini):    "GEMINI_API_KEY",
	}
)

type Provider struct {
	APIKey  string
	BaseURL string
}

type Message struct {
	Role string
	Text string
}

type Request struct {
	Model    string
	Messages []Message
}

type Piece struct {
	Text string
	End  *End
}

type End struct {
	InputTokens  int
	OutputTokens int
}

type Client struct {
	providers map[string]Provider
	bifrost   *bifrost.Bifrost
}

func ProvidersFromEnv(getenv func(string) string) map[string]Provider {
	providers := map[string]Provider{}
	for name, variable := range keyVariables {
		if key := getenv(variable); key != "" {
			providers[name] = Provider{APIKey: key}
		}
	}
	return providers
}

func SplitModel(id string) (provider, model string, ok bool) {
	provider, model, found := strings.Cut(id, "/")
	return provider, model, found && provider != "" && model != ""
}

func New(ctx context.Context, providers map[string]Provider, logger *slog.Logger) (*Client, error) {
	for name, provider := range providers {
		if _, known := keyVariables[name]; !known {
			return nil, fmt.Errorf("model provider %q is not one JamJar supports", name)
		}
		if provider.APIKey == "" {
			return nil, fmt.Errorf("model provider %q has an empty key", name)
		}
	}
	client := &Client{providers: providers}
	started, err := bifrost.Init(ctx, schemas.BifrostConfig{
		Account: &account{providers: providers},
		Logger:  &bifrostLogger{logger: logger},
	})
	if err != nil {
		return nil, fmt.Errorf("start bifrost: %w", err)
	}
	client.bifrost = started
	return client, nil
}

func (c *Client) Close() {
	c.bifrost.Shutdown()
}

func (c *Client) Providers() []string {
	names := make([]string, 0, len(c.providers))
	for name := range c.providers {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (c *Client) Stream(ctx context.Context, request Request) iter.Seq2[Piece, error] {
	return func(yield func(Piece, error) bool) {
		provider, model, ok := SplitModel(request.Model)
		if !ok {
			yield(Piece{}, fmt.Errorf("%w: got %q", ErrModelName, request.Model))
			return
		}
		if _, enabled := c.providers[provider]; !enabled {
			yield(Piece{}, fmt.Errorf("%w: %s", ErrProviderNotConfigured, provider))
			return
		}

		streamContext, cancel := context.WithCancel(ctx)
		defer cancel()
		stream, failure := c.bifrost.ChatCompletionStreamRequest(
			schemas.NewBifrostContext(streamContext, schemas.NoDeadline),
			&schemas.BifrostChatRequest{Provider: schemas.ModelProvider(provider), Model: model, Input: chatMessages(request.Messages)},
		)
		if failure != nil {
			yield(Piece{}, providerError(ctx, failure))
			return
		}
		defer func() {
			cancel()
			for range stream {
			}
		}()

		var end End
		for chunk := range stream {
			if chunk.BifrostError != nil {
				yield(Piece{}, providerError(ctx, chunk.BifrostError))
				return
			}
			response := chunk.BifrostChatResponse
			if response == nil {
				continue
			}
			if response.Usage != nil {
				end = End{InputTokens: response.Usage.PromptTokens, OutputTokens: response.Usage.CompletionTokens}
			}
			for _, choice := range response.Choices {
				if choice.ChatStreamResponseChoice == nil || choice.Delta == nil || choice.Delta.Content == nil || *choice.Delta.Content == "" {
					continue
				}
				if !yield(Piece{Text: *choice.Delta.Content}, nil) {
					return
				}
			}
		}
		if err := ctx.Err(); err != nil {
			yield(Piece{}, err)
			return
		}
		yield(Piece{End: &end}, nil)
	}
}

func chatMessages(messages []Message) []schemas.ChatMessage {
	converted := make([]schemas.ChatMessage, 0, len(messages))
	for _, message := range messages {
		converted = append(converted, schemas.ChatMessage{
			Role:    schemas.ChatMessageRole(message.Role),
			Content: &schemas.ChatMessageContent{ContentStr: &message.Text},
		})
	}
	return converted
}

func providerError(ctx context.Context, failure *schemas.BifrostError) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if failure.Error != nil && failure.Error.Message != "" {
		return fmt.Errorf("model provider: %s", failure.Error.Message)
	}
	return errors.New("model provider: the request failed with no message")
}

type account struct {
	providers map[string]Provider
}

func (a *account) GetConfiguredProviders() ([]schemas.ModelProvider, error) {
	names := make([]schemas.ModelProvider, 0, len(a.providers))
	for name := range a.providers {
		names = append(names, schemas.ModelProvider(name))
	}
	slices.Sort(names)
	return names, nil
}

func (a *account) GetKeysForProvider(_ context.Context, name schemas.ModelProvider) ([]schemas.Key, error) {
	provider, enabled := a.providers[string(name)]
	if !enabled {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotConfigured, name)
	}
	return []schemas.Key{{
		ID:     string(name),
		Name:   string(name),
		Value:  *schemas.NewSecretVar(provider.APIKey),
		Models: schemas.WhiteList{"*"},
		Weight: 1,
	}}, nil
}

func (a *account) GetConfigForProvider(name schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	provider, enabled := a.providers[string(name)]
	if !enabled {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotConfigured, name)
	}
	network := schemas.DefaultNetworkConfig
	network.BaseURL = provider.BaseURL
	return &schemas.ProviderConfig{
		NetworkConfig:            network,
		ConcurrencyAndBufferSize: schemas.DefaultConcurrencyAndBufferSize,
	}, nil
}
