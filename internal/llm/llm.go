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
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	bifrost "github.com/maximhq/bifrost/core"
	"github.com/maximhq/bifrost/core/schemas"

	"github.com/aaronburt/jamjar/internal/thinking"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"

	toolTypeFunction = "function"

	openCodeGo        = string(schemas.OpencodeGo)
	openCodeGoAddress = "https://opencode.ai/inference/go/openai"
	clientName        = "jamjar"

	deepSeek   = "deepseek"
	noThinking = "none"

	longestPatience = 30 * time.Minute
)

var (
	ErrProviderNotConfigured = errors.New("model provider is not turned on in Settings")
	ErrModelName             = errors.New("model must be named provider/model")
	errSilent                = errors.New("the model went quiet")

	hostedProviders = []schemas.ModelProvider{
		schemas.Anthropic, schemas.OpenAI, schemas.Gemini, schemas.OpencodeGo, schemas.OpenRouter, schemas.DeepSeek,
		schemas.Mistral, schemas.Groq, schemas.XAI, schemas.Cohere, schemas.Cerebras, schemas.Fireworks,
		schemas.Perplexity, schemas.Nebius, schemas.Parasail, schemas.HuggingFace, schemas.Baseten, schemas.BytePlus,
		schemas.MiniMax, schemas.Kimchi, schemas.Sarvam, schemas.Wafer,
	}
	ownProviders = []schemas.ModelProvider{schemas.Ollama, schemas.VLLM, schemas.SGL}
)

func Supported() []string {
	names := make([]string, 0, len(hostedProviders)+len(ownProviders))
	for _, provider := range slices.Concat(hostedProviders, ownProviders) {
		names = append(names, string(provider))
	}
	return names
}

func IsSupported(name string) bool {
	return slices.Contains(Supported(), name)
}

func NeedsAddress(name string) bool {
	return slices.Contains(ownProviders, schemas.ModelProvider(name))
}

func CheckAddress(address string) error {
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return errors.New("an address must start with http:// or https:// and name a host, with no user or password in it")
	}
	return nil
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
	Thinking        string
	Session         string
	System          string
	Messages        []Message
	Tools           []Tool
	MaxOutputTokens int
	Patience        time.Duration
}

type Piece struct {
	Text     string
	Thinking string
	End      *End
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
	account *account
	bifrost *bifrost.Bifrost
	levels  *levels
}

func SplitModel(id string) (provider, model string, ok bool) {
	provider, model, found := strings.Cut(id, "/")
	return provider, model, found && provider != "" && model != ""
}

func check(name string, provider Provider) error {
	if !IsSupported(name) {
		return fmt.Errorf("model provider %q is not one JamJar supports", name)
	}
	if NeedsAddress(name) {
		if err := CheckAddress(provider.BaseURL); err != nil {
			return fmt.Errorf("model provider %q: %w", name, err)
		}
		return nil
	}
	if provider.APIKey == "" {
		return fmt.Errorf("model provider %q has an empty key", name)
	}
	return nil
}

func New(ctx context.Context, providers map[string]Provider, logger *slog.Logger) (*Client, error) {
	for name, provider := range providers {
		if err := check(name, provider); err != nil {
			return nil, err
		}
	}
	list, err := thinking.Load()
	if err != nil {
		return nil, err
	}
	client := &Client{account: &account{providers: maps.Clone(providers)}, levels: &levels{packed: list}}
	schemas.SetCapabilityResolver(client.levels.capabilities)
	started, err := bifrost.Init(ctx, schemas.BifrostConfig{
		Account: client.account,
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

func (c *Client) Set(name string, provider Provider) error {
	if err := check(name, provider); err != nil {
		return err
	}
	c.account.set(name, provider)
	if err := c.bifrost.UpdateProvider(schemas.ModelProvider(name)); err != nil {
		c.account.remove(name)
		return fmt.Errorf("change model provider %s: %w", name, err)
	}
	return nil
}

func (c *Client) Remove(name string) {
	c.account.remove(name)
}

func (c *Client) Providers() []string {
	return c.account.names()
}

func (c *Client) Stream(ctx context.Context, request Request) iter.Seq2[Piece, error] {
	return func(yield func(Piece, error) bool) {
		provider, model, ok := SplitModel(request.Model)
		if !ok {
			yield(Piece{}, fmt.Errorf("%w: got %q", ErrModelName, request.Model))
			return
		}
		if _, enabled := c.account.provider(provider); !enabled {
			yield(Piece{}, fmt.Errorf("%w: %s", ErrProviderNotConfigured, provider))
			return
		}

		request.Thinking = c.usableLevel(ctx, request.Model, request.Thinking)
		chatRequest, err := chatRequest(provider, model, request)
		if err != nil {
			yield(Piece{}, err)
			return
		}

		if request.Patience <= 0 || request.Patience > longestPatience {
			yield(Piece{}, fmt.Errorf("patience must be over nothing and at most %s: got %s", longestPatience, request.Patience))
			return
		}

		streamContext, abandon := context.WithCancelCause(ctx)
		cancel := func() { abandon(nil) }
		defer cancel()
		silence := time.AfterFunc(request.Patience, func() { abandon(errSilent) })
		defer silence.Stop()
		failed := func(failure *schemas.BifrostError) error {
			if ctx.Err() == nil && errors.Is(context.Cause(streamContext), errSilent) {
				return &Error{Message: fmt.Sprintf("the model said nothing for %d seconds", int(request.Patience.Seconds())), Retryable: true}
			}
			return providerError(ctx, failure)
		}
		callContext := schemas.NewBifrostContext(streamContext, schemas.NoDeadline)
		if request.Session != "" {
			callContext.SetValue(schemas.BifrostContextKeySessionID, request.Session)
		}
		stream, failure := c.bifrost.ChatCompletionStreamRequest(callContext, chatRequest)
		if failure != nil {
			yield(Piece{}, failed(failure))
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
			silence.Reset(request.Patience)
			if chunk.BifrostError != nil {
				yield(Piece{}, failed(chunk.BifrostError))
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
				if choice.Delta.Reasoning != nil && *choice.Delta.Reasoning != "" {
					thinking.WriteString(*choice.Delta.Reasoning)
					if !yield(Piece{Thinking: *choice.Delta.Reasoning}, nil) {
						return
					}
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
		if streamContext.Err() != nil {
			yield(Piece{}, failed(nil))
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
			thinking := message.Thinking
			if thinking == "" && needsThinking(provider, model) {
				thinking = noThinking
			}
			if len(message.ToolCalls) > 0 || thinking != "" {
				converted.ChatAssistantMessage = &schemas.ChatAssistantMessage{ToolCalls: chatToolCalls(message.ToolCalls)}
			}
			if thinking != "" {
				converted.ChatAssistantMessage.Reasoning = &thinking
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
	if request.MaxOutputTokens == 0 && len(request.Tools) == 0 && request.Thinking == "" {
		return chat, nil
	}
	chat.Params = &schemas.ChatParameters{}
	if request.Thinking != "" {
		chat.Params.Reasoning = &schemas.ChatReasoning{Effort: &request.Thinking}
	}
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

func needsThinking(provider, model string) bool {
	return strings.Contains(strings.ToLower(provider+"/"+model), deepSeek)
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
	mu        sync.RWMutex
	providers map[string]Provider
}

func (a *account) set(name string, provider Provider) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.providers == nil {
		a.providers = map[string]Provider{}
	}
	a.providers[name] = provider
}

func (a *account) remove(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.providers, name)
}

func (a *account) provider(name string) (Provider, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	provider, enabled := a.providers[name]
	return provider, enabled
}

func (a *account) names() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return slices.Sorted(maps.Keys(a.providers))
}

func (a *account) GetConfiguredProviders() ([]schemas.ModelProvider, error) {
	var names []schemas.ModelProvider
	for _, name := range a.names() {
		names = append(names, schemas.ModelProvider(name))
	}
	return names, nil
}

func (a *account) GetKeysForProvider(_ context.Context, name schemas.ModelProvider) ([]schemas.Key, error) {
	provider, enabled := a.provider(string(name))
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
	provider, enabled := a.provider(string(name))
	if !enabled {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotConfigured, name)
	}
	network := schemas.DefaultNetworkConfig
	network.BaseURL = provider.BaseURL
	network.DefaultRequestTimeoutInSeconds = int(longestPatience.Seconds())
	network.StreamIdleTimeoutInSeconds = int(longestPatience.Seconds())
	network.AllowPrivateNetwork = NeedsAddress(string(name))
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
