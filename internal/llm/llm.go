package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	bifrost "github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"

	toolTypeFunction = "function"

	openCodeGo        = string(schemas.OpencodeGo)
	openCodeGoAddress = "https://opencode.ai/inference/go/openai"
	clientName        = "jamjar"
)

var (
	ErrProviderNotConfigured = errors.New("model provider is not turned on in the settings file")
	ErrModelName             = errors.New("model must be named provider/model")

	hostedProviders = []schemas.ModelProvider{
		schemas.Anthropic, schemas.OpenAI, schemas.Gemini, schemas.OpencodeGo, schemas.OpenRouter, schemas.DeepSeek,
		schemas.Mistral, schemas.Groq, schemas.XAI, schemas.Cohere, schemas.Cerebras, schemas.Fireworks,
		schemas.Perplexity, schemas.Nebius, schemas.Parasail, schemas.HuggingFace, schemas.Baseten, schemas.BytePlus,
		schemas.MiniMax, schemas.Kimchi, schemas.Sarvam, schemas.Wafer,
	}
	addressVariables = map[string]string{
		string(schemas.Ollama): "OLLAMA_URL",
		string(schemas.VLLM):   "VLLM_URL",
		string(schemas.SGL):    "SGLANG_URL",
	}
	settingLines = namedSettingLines()
)

func namedSettingLines() map[string]string {
	lines := map[string]string{}
	for _, provider := range hostedProviders {
		name := string(provider)
		lines[name] = strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_API_KEY"
	}
	lines[openCodeGo] = "OPENCODE_API_KEY"
	for name, line := range addressVariables {
		lines[name] = line
	}
	return lines
}

func onTheOwnersMachine(name string) bool {
	_, local := addressVariables[name]
	return local
}

type Provider struct {
	APIKey  string
	BaseURL string
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

type Message struct {
	Role       string
	Text       string
	Thinking   string
	ToolCalls  []ToolCall
	ToolCallID string
	IsError    bool
}

type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

type Request struct {
	Model           string
	Session         string
	System          string
	Messages        []Message
	Tools           []Tool
	MaxOutputTokens int
}

type Piece struct {
	Text string
	End  *End
}

type End struct {
	InputTokens  int
	OutputTokens int
	Thinking     string
	ToolCalls    []ToolCall
	CutOff       bool
}

type Error struct {
	Message   string
	Retryable bool
}

func (e *Error) Error() string {
	return "model provider: " + e.Message
}

type Client struct {
	providers map[string]Provider
	bifrost   *bifrost.Bifrost
}

func SettingLines() map[string]string {
	return maps.Clone(settingLines)
}

func ProvidersFromEnv(getenv func(string) string) map[string]Provider {
	providers := map[string]Provider{}
	for name, line := range settingLines {
		value := getenv(line)
		switch {
		case value == "":
		case onTheOwnersMachine(name):
			providers[name] = Provider{BaseURL: value}
		default:
			providers[name] = Provider{APIKey: value}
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
		if _, known := settingLines[name]; !known {
			return nil, fmt.Errorf("model provider %q is not one JamJar supports", name)
		}
		if onTheOwnersMachine(name) {
			if !strings.HasPrefix(provider.BaseURL, "http://") && !strings.HasPrefix(provider.BaseURL, "https://") {
				return nil, fmt.Errorf("model provider %q needs an address starting with http:// or https://, got %q", name, provider.BaseURL)
			}
			continue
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

		chatRequest, err := chatRequest(provider, model, request)
		if err != nil {
			yield(Piece{}, err)
			return
		}

		streamContext, cancel := context.WithCancel(ctx)
		defer cancel()
		callContext := schemas.NewBifrostContext(streamContext, schemas.NoDeadline)
		if request.Session != "" {
			callContext.SetValue(schemas.BifrostContextKeySessionID, request.Session)
		}
		stream, failure := c.bifrost.ChatCompletionStreamRequest(callContext, chatRequest)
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
		var calls toolCalls
		var thinking strings.Builder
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
				end.InputTokens = response.Usage.PromptTokens
				end.OutputTokens = response.Usage.CompletionTokens
			}
			for _, choice := range response.Choices {
				if choice.FinishReason != nil && *choice.FinishReason == string(schemas.BifrostFinishReasonLength) {
					end.CutOff = true
				}
				if choice.ChatStreamResponseChoice == nil || choice.Delta == nil {
					continue
				}
				calls.add(choice.Delta.ToolCalls)
				if choice.Delta.Reasoning != nil {
					thinking.WriteString(*choice.Delta.Reasoning)
				}
				if choice.Delta.Content == nil || *choice.Delta.Content == "" {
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
		end.ToolCalls = calls.inOrder()
		end.Thinking = thinking.String()
		yield(Piece{End: &end}, nil)
	}
}

type toolCalls struct {
	byIndex map[uint16]*ToolCall
	order   []uint16
}

func (c *toolCalls) add(deltas []schemas.ChatAssistantMessageToolCall) {
	for _, delta := range deltas {
		call, started := c.byIndex[delta.Index]
		if !started {
			if c.byIndex == nil {
				c.byIndex = map[uint16]*ToolCall{}
			}
			call = &ToolCall{}
			c.byIndex[delta.Index] = call
			c.order = append(c.order, delta.Index)
		}
		if delta.ID != nil && *delta.ID != "" {
			call.ID = *delta.ID
		}
		if delta.Function.Name != nil && *delta.Function.Name != "" {
			call.Name = *delta.Function.Name
		}
		call.Arguments += delta.Function.Arguments
	}
}

func (c *toolCalls) inOrder() []ToolCall {
	if len(c.order) == 0 {
		return nil
	}
	calls := make([]ToolCall, 0, len(c.order))
	for _, index := range c.order {
		calls = append(calls, *c.byIndex[index])
	}
	return calls
}

func chatRequest(provider, model string, request Request) (*schemas.BifrostChatRequest, error) {
	messages := make([]schemas.ChatMessage, 0, len(request.Messages)+1)
	if request.System != "" {
		messages = append(messages, schemas.ChatMessage{
			Role:    schemas.ChatMessageRoleSystem,
			Content: &schemas.ChatMessageContent{ContentStr: &request.System},
		})
	}
	for _, message := range request.Messages {
		converted := schemas.ChatMessage{
			Role:    schemas.ChatMessageRole(message.Role),
			Content: &schemas.ChatMessageContent{ContentStr: &message.Text},
		}
		switch message.Role {
		case RoleAssistant:
			if len(message.ToolCalls) > 0 || message.Thinking != "" {
				converted.ChatAssistantMessage = &schemas.ChatAssistantMessage{ToolCalls: chatToolCalls(message.ToolCalls)}
			}
			if message.Thinking != "" {
				converted.ChatAssistantMessage.Reasoning = &message.Thinking
			}
		case RoleTool:
			converted.ChatToolMessage = &schemas.ChatToolMessage{ToolCallID: &message.ToolCallID}
			if message.IsError {
				converted.ChatToolMessage.IsError = &message.IsError
			}
		}
		messages = append(messages, converted)
	}

	chat := &schemas.BifrostChatRequest{Provider: schemas.ModelProvider(provider), Model: model, Input: messages}
	if request.MaxOutputTokens == 0 && len(request.Tools) == 0 {
		return chat, nil
	}
	chat.Params = &schemas.ChatParameters{}
	if request.MaxOutputTokens > 0 {
		chat.Params.MaxCompletionTokens = &request.MaxOutputTokens
	}
	for _, tool := range request.Tools {
		var parameters schemas.ToolFunctionParameters
		if err := json.Unmarshal(tool.Parameters, &parameters); err != nil {
			return nil, fmt.Errorf("tool %s: parameters are not a JSON schema: %w", tool.Name, err)
		}
		chat.Params.Tools = append(chat.Params.Tools, schemas.ChatTool{
			Type:     schemas.ChatToolTypeFunction,
			Function: &schemas.ChatToolFunction{Name: tool.Name, Description: &tool.Description, Parameters: &parameters},
		})
	}
	return chat, nil
}

func chatToolCalls(calls []ToolCall) []schemas.ChatAssistantMessageToolCall {
	converted := make([]schemas.ChatAssistantMessageToolCall, 0, len(calls))
	for index, call := range calls {
		callType := toolTypeFunction
		converted = append(converted, schemas.ChatAssistantMessageToolCall{
			Index:    uint16(index),
			Type:     &callType,
			ID:       &call.ID,
			Function: schemas.ChatAssistantMessageToolCallFunction{Name: &call.Name, Arguments: call.Arguments},
		})
	}
	return converted
}

func providerError(ctx context.Context, failure *schemas.BifrostError) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message := "the request failed with no message"
	if failure.Error != nil && failure.Error.Message != "" {
		message = failure.Error.Message
	}
	return &Error{Message: message, Retryable: worthRetrying(failure.StatusCode)}
}

func worthRetrying(status *int) bool {
	if status == nil {
		return true
	}
	return *status == http.StatusRequestTimeout || *status == http.StatusTooManyRequests || *status >= http.StatusInternalServerError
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
	key := schemas.Key{
		ID:     string(name),
		Name:   string(name),
		Value:  *schemas.NewSecretVar(provider.APIKey),
		Models: schemas.WhiteList{"*"},
		Weight: 1,
	}
	address := *schemas.NewSecretVar(provider.BaseURL)
	switch name {
	case schemas.Ollama:
		key.OllamaKeyConfig = &schemas.OllamaKeyConfig{URL: address}
	case schemas.VLLM:
		key.VLLMKeyConfig = &schemas.VLLMKeyConfig{URL: address}
	case schemas.SGL:
		key.SGLKeyConfig = &schemas.SGLKeyConfig{URL: address}
	}
	return []schemas.Key{key}, nil
}

func (a *account) GetConfigForProvider(name schemas.ModelProvider) (*schemas.ProviderConfig, error) {
	provider, enabled := a.providers[string(name)]
	if !enabled {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotConfigured, name)
	}
	network := schemas.DefaultNetworkConfig
	network.BaseURL = provider.BaseURL
	network.AllowPrivateNetwork = onTheOwnersMachine(string(name))
	if string(name) == openCodeGo {
		if network.BaseURL == "" {
			network.BaseURL = openCodeGoAddress
		}
		network.ExtraHeaders = map[string]schemas.SecretVar{"User-Agent": *schemas.NewSecretVar(clientName)}
	}
	return &schemas.ProviderConfig{
		NetworkConfig:            network,
		ConcurrencyAndBufferSize: schemas.DefaultConcurrencyAndBufferSize,
	}, nil
}
