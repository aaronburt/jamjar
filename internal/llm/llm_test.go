package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maximhq/bifrost/core/schemas"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type seenRequest struct {
	path    string
	key     string
	body    string
	session string
	client  string
}

type standIn struct {
	server *httptest.Server
	mu     sync.Mutex
	seen   []seenRequest
	reply  func(w http.ResponseWriter, r *http.Request)
}

func newStandIn(t *testing.T) *standIn {
	t.Helper()
	s := &standIn{}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		key := r.Header.Get("Authorization") + r.Header.Get("x-api-key") + r.Header.Get("x-goog-api-key")
		s.mu.Lock()
		s.seen = append(s.seen, seenRequest{
			path:    r.URL.Path,
			key:     key,
			body:    string(body),
			session: r.Header.Get("x-opencode-session"),
			client:  r.Header.Get("User-Agent"),
		})
		reply := s.reply
		s.mu.Unlock()
		if reply != nil {
			reply(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		switch {
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			writeEvents(w, openAIReply...)
		case strings.HasSuffix(r.URL.Path, "/v2/chat"):
			writeEvents(w, cohereReply...)
		case strings.HasSuffix(r.URL.Path, "/messages"):
			writeEvents(w, anthropicReply...)
		case strings.Contains(r.URL.Path, ":streamGenerateContent"):
			writeEvents(w, geminiReply...)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *standIn) requests() []seenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seenRequest(nil), s.seen...)
}

func writeEvents(w http.ResponseWriter, events ...string) {
	for _, event := range events {
		fmt.Fprint(w, event+"\n\n")
		w.(http.Flusher).Flush()
	}
}

var openAIReply = []string{
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"role":"assistant","content":"Hel"},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"content":"lo"},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`,
	`data: [DONE]`,
}

var openAIReplyCountingTokensOnItsLastPiece = []string{
	openAIReply[0],
	openAIReply[1],
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`,
	`data: [DONE]`,
}

var cohereReply = []string{
	"event: message-start\n" + `data: {"type":"message-start","id":"m1","delta":{"message":{"role":"assistant","content":[],"tool_plan":"","tool_calls":[],"citations":[]}}}`,
	"event: content-start\n" + `data: {"type":"content-start","index":0,"delta":{"message":{"content":{"type":"text","text":""}}}}`,
	"event: content-delta\n" + `data: {"type":"content-delta","index":0,"delta":{"message":{"content":{"text":"Hel"}}}}`,
	"event: content-delta\n" + `data: {"type":"content-delta","index":0,"delta":{"message":{"content":{"text":"lo"}}}}`,
	"event: content-end\n" + `data: {"type":"content-end","index":0}`,
	"event: message-end\n" + `data: {"type":"message-end","delta":{"finish_reason":"COMPLETE","usage":{"billed_units":{"input_tokens":5,"output_tokens":2},"tokens":{"input_tokens":5,"output_tokens":2}}}}`,
}

var anthropicReply = []string{
	"event: message_start\n" + `data: {"type":"message_start","message":{"id":"m1","type":"message","role":"assistant","model":"test-model","content":[],"stop_reason":null,"usage":{"input_tokens":5,"output_tokens":0}}}`,
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}`,
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}`,
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":0}`,
	"event: message_delta\n" + `data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`,
	"event: message_stop\n" + `data: {"type":"message_stop"}`,
}

var geminiReply = []string{
	`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"Hel"}]},"index":0}]}`,
	`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"lo"}]},"finishReason":"STOP","index":0}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2,"totalTokenCount":7}}`,
}

func newClient(t *testing.T, providers map[string]Provider) *Client {
	t.Helper()
	client, err := New(context.Background(), providers, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	return client
}

func allThree(baseURL string) map[string]Provider {
	return map[string]Provider{
		"anthropic": {APIKey: "key-for-anthropic", BaseURL: baseURL},
		"openai":    {APIKey: "key-for-openai", BaseURL: baseURL},
		"gemini":    {APIKey: "key-for-gemini", BaseURL: baseURL},
	}
}

func collect(t *testing.T, client *Client, ctx context.Context, model string) (text string, end *End, err error) {
	t.Helper()
	request := Request{Model: model, Patience: time.Minute, Messages: []Message{{Role: RoleUser, Text: "Say hello"}}}
	for piece, pieceErr := range client.Stream(ctx, request) {
		if pieceErr != nil {
			return text, end, pieceErr
		}
		require.Nil(t, end, "a piece arrived after the end piece")
		text += piece.Text
		end = piece.End
	}
	return text, end, nil
}

func TestStreamPassesOnEachPieceAndEndsWithTokenCounts(t *testing.T) {
	provider := newStandIn(t)
	client := newClient(t, allThree(provider.server.URL))

	for _, name := range []string{"openai", "anthropic", "gemini"} {
		text, end, err := collect(t, client, context.Background(), name+"/test-model")

		require.NoError(t, err, name)
		assert.Equal(t, "Hello", text, name)
		require.NotNil(t, end, name)
		assert.Equal(t, End{InputTokens: 5, OutputTokens: 2}, *end, name)
	}

	requests := provider.requests()
	require.Len(t, requests, 3)
	assert.Equal(t, "/v1/chat/completions", requests[0].path)
	assert.Equal(t, "Bearer key-for-openai", requests[0].key)
	assert.Equal(t, "/v1/messages", requests[1].path)
	assert.Equal(t, "key-for-anthropic", requests[1].key)
	assert.Equal(t, "/models/test-model:streamGenerateContent", requests[2].path)
	assert.Equal(t, "key-for-gemini", requests[2].key)
	for _, request := range requests {
		assert.Contains(t, request.body, "Say hello")
	}
}

func TestStreamRefusesAProviderWithNoKeyWithoutCallingAnyone(t *testing.T) {
	provider := newStandIn(t)
	client := newClient(t, map[string]Provider{"openai": {APIKey: "key-for-openai", BaseURL: provider.server.URL}})

	for _, model := range []string{"anthropic/test-model", "made-up/test-model"} {
		_, _, err := collect(t, client, context.Background(), model)
		assert.ErrorIs(t, err, ErrProviderNotConfigured, model)
	}
	assert.Empty(t, provider.requests())
}

func TestStreamRefusesAModelNotNamedAsProviderAndModel(t *testing.T) {
	client := newClient(t, allThree("http://127.0.0.1:1"))

	for _, model := range []string{"", "test-model", "openai/", "/test-model"} {
		_, _, err := collect(t, client, context.Background(), model)
		assert.ErrorIs(t, err, ErrModelName, model)
	}
}

func TestStreamReportsTheProvidersOwnError(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"that key is not valid","type":"invalid_request_error"}}`)
	}
	client := newClient(t, allThree(provider.server.URL))

	text, end, err := collect(t, client, context.Background(), "openai/test-model")

	require.ErrorContains(t, err, "that key is not valid")
	assert.Empty(t, text)
	assert.Nil(t, end)
}

func TestStreamStopsWhenTheCallerCancels(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeEvents(w, openAIReply[0])
		<-r.Context().Done()
	}
	client := newClient(t, allThree(provider.server.URL))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var text string
	var streamErr error
	for piece, err := range client.Stream(ctx, Request{Model: "openai/test-model", Patience: time.Minute, Messages: []Message{{Role: RoleUser, Text: "Say hello"}}}) {
		if err != nil {
			streamErr = err
			break
		}
		text += piece.Text
		require.Nil(t, piece.End)
		cancel()
	}

	assert.Equal(t, "Hel", text)
	assert.ErrorIs(t, streamErr, context.Canceled)
}

func TestProvidersListsTheEnabledOnesInOrder(t *testing.T) {
	client := newClient(t, map[string]Provider{"openai": {APIKey: "a"}, "anthropic": {APIKey: "b"}})

	assert.Equal(t, []string{"anthropic", "openai"}, client.Providers())
}

func TestNewRefusesAProviderJamJarDoesNotSupportOrOneWithoutAKey(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	for _, name := range []string{"github-copilot", "replicate", "runware", "opencode-zen", "azure", "bedrock", "vertex", "made-up"} {
		_, err := New(context.Background(), map[string]Provider{name: {APIKey: "a"}}, logger)
		require.ErrorContains(t, err, name, name)
	}
	_, keyless := New(context.Background(), map[string]Provider{"openai": {}}, logger)
	require.ErrorContains(t, keyless, "openai")
}

func TestNewRefusesAnAddressThatIsNotAWebAddress(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	for _, address := range []string{"", "localhost:11434", "ftp://192.168.1.5", "host.docker.internal"} {
		for _, name := range []string{"ollama", "vllm", "sgl"} {
			_, err := New(context.Background(), map[string]Provider{name: {BaseURL: address}}, logger)
			require.ErrorContains(t, err, name, address)
			require.ErrorContains(t, err, "http://", address)
		}
	}
}

var approvedProviders = []string{
	"anthropic",
	"openai",
	"gemini",
	"opencode-go",
	"openrouter",
	"deepseek",
	"mistral",
	"groq",
	"xai",
	"cohere",
	"cerebras",
	"fireworks",
	"perplexity",
	"nebius",
	"parasail",
	"huggingface",
	"baseten",
	"byteplus",
	"minimax",
	"kimchi",
	"sarvam",
	"wafer",
	"ollama",
	"vllm",
	"sgl",
}

var onTheOwnersMachines = []string{"ollama", "vllm", "sgl"}

func TestTheApprovedProvidersAreSupportedAndOnlyOwnServersNeedAnAddress(t *testing.T) {
	assert.Equal(t, approvedProviders, Supported())
	for _, name := range approvedProviders {
		assert.Equal(t, slices.Contains(onTheOwnersMachines, name), NeedsAddress(name), name)
	}
}

func TestAProviderCanBeAddedChangedAndRemovedWhileRunning(t *testing.T) {
	first, second := newStandIn(t), newStandIn(t)
	client := newClient(t, nil)
	ask := func() error {
		_, _, err := collect(t, client, context.Background(), "openai/test-model")
		return err
	}
	require.ErrorIs(t, ask(), ErrProviderNotConfigured)

	require.NoError(t, client.Set("openai", Provider{APIKey: "key-one", BaseURL: first.server.URL}))
	require.NoError(t, ask())
	require.Len(t, first.requests(), 1)
	assert.Contains(t, first.requests()[0].key, "key-one")

	require.NoError(t, client.Set("openai", Provider{APIKey: "key-two", BaseURL: second.server.URL}))
	require.NoError(t, ask())
	assert.Len(t, first.requests(), 1)
	require.Len(t, second.requests(), 1)
	assert.Contains(t, second.requests()[0].key, "key-two")

	client.Remove("openai")
	require.ErrorIs(t, ask(), ErrProviderNotConfigured)
	assert.Empty(t, client.Providers())

	require.NoError(t, client.Set("openai", Provider{APIKey: "key-three", BaseURL: first.server.URL}))
	require.NoError(t, ask())
	assert.Len(t, first.requests(), 2)
	require.Error(t, client.Set("made-up", Provider{APIKey: "a"}))
}

func TestEveryApprovedProviderCanHoldAChatThroughJamJar(t *testing.T) {
	for _, name := range approvedProviders {
		t.Run(name, func(t *testing.T) {
			provider := newStandIn(t)
			if name == "perplexity" || name == "cerebras" {
				provider.reply = func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/event-stream")
					writeEvents(w, openAIReplyCountingTokensOnItsLastPiece...)
				}
			}
			settings := Provider{APIKey: "key-for-" + name, BaseURL: provider.server.URL}
			if slices.Contains(onTheOwnersMachines, name) {
				settings = Provider{BaseURL: provider.server.URL}
			}
			client := newClient(t, map[string]Provider{name: settings})

			text, end, err := finish(t, client, toolRequest(name+"/test-org/test-model"))

			require.NoError(t, err)
			assert.Equal(t, "Hello", text)
			require.NotNil(t, end)
			assert.Equal(t, 5, end.InputTokens)
			assert.Equal(t, 2, end.OutputTokens)
			requests := provider.requests()
			require.Len(t, requests, 1)
			for _, sent := range []string{"Work carefully.", "What is here?", "whoami", "jamjar-result", "Run a shell command."} {
				assert.Contains(t, requests[0].body, sent)
			}
			if slices.Contains(onTheOwnersMachines, name) {
				assert.Empty(t, requests[0].key)
			} else {
				assert.Contains(t, requests[0].key, "key-for-"+name)
			}
		})
	}
}

func TestOnlyProvidersOnTheOwnersMachinesMayCallPrivateAddresses(t *testing.T) {
	providers := map[string]Provider{}
	for _, name := range approvedProviders {
		providers[name] = Provider{APIKey: "a", BaseURL: "http://192.168.1.5:8000"}
	}
	all := &account{providers: providers}

	for _, name := range approvedProviders {
		config, err := all.GetConfigForProvider(schemas.ModelProvider(name))
		require.NoError(t, err, name)
		assert.Equal(t, slices.Contains(onTheOwnersMachines, name), config.NetworkConfig.AllowPrivateNetwork, name)
	}
}

func TestSplitModelSeparatesProviderFromModelAtTheFirstSlash(t *testing.T) {
	provider, model, ok := SplitModel("openai/org/test-model")

	assert.True(t, ok)
	assert.Equal(t, "openai", provider)
	assert.Equal(t, "org/test-model", model)
}

var openAIToolReply = []string{
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"role":"assistant","content":"Checking."},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"run_command","arguments":""}}]},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"comm"}}]},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"and\":\"ls\"}"}}]},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"call_2","type":"function","function":{"name":"run_command","arguments":"{\"command\":\"pwd\"}"}}]},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`,
	`data: [DONE]`,
}

var anthropicToolReply = []string{
	"event: message_start\n" + `data: {"type":"message_start","message":{"id":"m1","type":"message","role":"assistant","model":"test-model","content":[],"stop_reason":null,"usage":{"input_tokens":5,"output_tokens":0}}}`,
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Checking."}}`,
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":0}`,
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"run_command","input":{}}}`,
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"comm"}}`,
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"and\":\"ls\"}"}}`,
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":1}`,
	"event: content_block_start\n" + `data: {"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_2","name":"run_command","input":{}}}`,
	"event: content_block_delta\n" + `data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"command\":\"pwd\"}"}}`,
	"event: content_block_stop\n" + `data: {"type":"content_block_stop","index":2}`,
	"event: message_delta\n" + `data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":2}}`,
	"event: message_stop\n" + `data: {"type":"message_stop"}`,
}

var geminiToolReply = []string{
	`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"Checking."}]},"index":0}]}`,
	`data: {"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"run_command","args":{"command":"ls"}}},{"functionCall":{"name":"run_command","args":{"command":"pwd"}}}]},"finishReason":"STOP","index":0}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2,"totalTokenCount":7}}`,
}

func replyWithTools(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	switch {
	case strings.HasSuffix(r.URL.Path, "/chat/completions"):
		writeEvents(w, openAIToolReply...)
	case strings.HasSuffix(r.URL.Path, "/messages"):
		writeEvents(w, anthropicToolReply...)
	default:
		writeEvents(w, geminiToolReply...)
	}
}

func toolRequest(model string) Request {
	return Request{
		Patience:        time.Minute,
		Model:           model,
		System:          "Work carefully.",
		MaxOutputTokens: 8192,
		Tools: []Tool{{
			Name:        "run_command",
			Description: "Run a shell command.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}`),
		}},
		Messages: []Message{
			{Role: RoleUser, Text: "What is here?"},
			{Role: RoleAssistant, Text: "Looking.", ToolCalls: []ToolCall{{ID: "call_0", Name: "run_command", Arguments: `{"command":"whoami"}`}}},
			{Role: RoleTool, ToolCallID: "call_0", Text: "jamjar-result"},
		},
	}
}

func finish(t *testing.T, client *Client, request Request) (text string, end *End, err error) {
	t.Helper()
	for piece, pieceErr := range client.Stream(context.Background(), request) {
		if pieceErr != nil {
			return text, end, pieceErr
		}
		text += piece.Text
		end = piece.End
	}
	return text, end, nil
}

func TestStreamSendsToolsAndEarlierToolUseAndCollectsTheToolCallsAskedFor(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = replyWithTools
	client := newClient(t, allThree(provider.server.URL))

	for _, name := range []string{"openai", "anthropic", "gemini"} {
		text, end, err := finish(t, client, toolRequest(name+"/test-model"))

		require.NoError(t, err, name)
		assert.Equal(t, "Checking.", text, name)
		require.NotNil(t, end, name)
		assert.Equal(t, 5, end.InputTokens, name)
		assert.Equal(t, 2, end.OutputTokens, name)
		assert.False(t, end.CutOff, name)
		require.Len(t, end.ToolCalls, 2, name)
		assert.NotEmpty(t, end.ToolCalls[0].ID, name)
		assert.NotEmpty(t, end.ToolCalls[1].ID, name)
		assert.NotEqual(t, end.ToolCalls[0].ID, end.ToolCalls[1].ID, name)
		assert.Equal(t, "run_command", end.ToolCalls[0].Name, name)
		assert.Equal(t, "run_command", end.ToolCalls[1].Name, name)
		assert.JSONEq(t, `{"command":"ls"}`, end.ToolCalls[0].Arguments, name)
		assert.JSONEq(t, `{"command":"pwd"}`, end.ToolCalls[1].Arguments, name)
	}

	requests := provider.requests()
	require.Len(t, requests, 3)
	for _, request := range requests {
		for _, sent := range []string{"Work carefully.", "What is here?", "Looking.", "whoami", "call_0", "jamjar-result", "Run a shell command.", "8192"} {
			assert.Contains(t, request.body, sent, request.path)
		}
	}
}

func TestStreamSaysWhenAReplyWasCutOffAtTheLengthLimit(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeEvents(w, openAIReply[0], strings.Replace(openAIReply[2], `"stop"`, `"length"`, 1), openAIReply[3], openAIReply[4])
	}
	client := newClient(t, allThree(provider.server.URL))

	text, end, err := collect(t, client, context.Background(), "openai/test-model")

	require.NoError(t, err)
	assert.Equal(t, "Hel", text)
	require.NotNil(t, end)
	assert.True(t, end.CutOff)
}

func TestStreamSaysWhetherAFailureIsWorthRetrying(t *testing.T) {
	status := http.StatusOK
	provider := newStandIn(t)
	provider.reply = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, `{"error":{"message":"the provider said no","type":"some_error"}}`)
	}
	client := newClient(t, allThree(provider.server.URL))

	for code, retryable := range map[int]bool{
		http.StatusTooManyRequests:     true,
		http.StatusInternalServerError: true,
		http.StatusServiceUnavailable:  true,
		http.StatusUnauthorized:        false,
		http.StatusBadRequest:          false,
		http.StatusNotFound:            false,
	} {
		status = code
		_, _, err := collect(t, client, context.Background(), "openai/test-model")

		var failure *Error
		require.ErrorAs(t, err, &failure, "status %d", code)
		assert.Equal(t, retryable, failure.Retryable, "status %d", code)
		assert.Equal(t, "the provider said no", failure.Message, "status %d", code)
	}
}

func TestStreamCallsAProviderThatCannotBeReachedWorthRetrying(t *testing.T) {
	provider := newStandIn(t)
	client := newClient(t, allThree(provider.server.URL))
	provider.server.Close()

	_, _, err := collect(t, client, context.Background(), "openai/test-model")

	var failure *Error
	require.ErrorAs(t, err, &failure)
	assert.True(t, failure.Retryable)
}

func TestStreamCallsOpenCodeGoWithTheSessionAndJamJarsName(t *testing.T) {
	provider := newStandIn(t)
	client := newClient(t, map[string]Provider{
		"opencode-go": {APIKey: "key-for-opencode", BaseURL: provider.server.URL},
		"openai":      {APIKey: "key-for-openai", BaseURL: provider.server.URL},
	})
	ask := func(model string) {
		request := Request{Model: model, Patience: time.Minute, Session: "jamjar-job-7", Messages: []Message{{Role: RoleUser, Text: "Say hello"}}}
		text, end, err := finish(t, client, request)
		require.NoError(t, err, model)
		assert.Equal(t, "Hello", text, model)
		require.NotNil(t, end, model)
	}

	ask("opencode-go/deepseek-v4.1-flash")
	ask("opencode-go/deepseek-v4.1-flash")
	ask("openai/test-model")

	requests := provider.requests()
	require.Len(t, requests, 3)
	for _, request := range requests[:2] {
		assert.Equal(t, "/v1/chat/completions", request.path)
		assert.Equal(t, "Bearer key-for-opencode", request.key)
		assert.Equal(t, "jamjar-job-7", request.session)
		assert.Equal(t, "jamjar", request.client)
		assert.Contains(t, request.body, `"model":"deepseek-v4.1-flash"`)
	}
	assert.Empty(t, requests[2].session)
	assert.NotEqual(t, "jamjar", requests[2].client)
}

func TestOpenCodeGoIsCalledAtItsAgreedAddressUnlessGivenAnother(t *testing.T) {
	agreed := &account{providers: map[string]Provider{"opencode-go": {APIKey: "a"}, "openai": {APIKey: "b"}}}
	moved := &account{providers: map[string]Provider{"opencode-go": {APIKey: "a", BaseURL: "http://127.0.0.1:9"}}}

	openCode, err := agreed.GetConfigForProvider("opencode-go")
	require.NoError(t, err)
	openAI, err := agreed.GetConfigForProvider("openai")
	require.NoError(t, err)
	elsewhere, err := moved.GetConfigForProvider("opencode-go")
	require.NoError(t, err)

	assert.Equal(t, "https://opencode.ai/inference/go/openai", openCode.NetworkConfig.BaseURL)
	assert.Empty(t, openAI.NetworkConfig.BaseURL)
	assert.Equal(t, "http://127.0.0.1:9", elsewhere.NetworkConfig.BaseURL)
}

var thinkingReply = []string{
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"deepseek-v4.1-flash","choices":[{"index":0,"delta":{"role":"assistant","content":"","reasoning_content":"The owner wants a list. "},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"deepseek-v4.1-flash","choices":[{"index":0,"delta":{"reasoning_content":"I will run ls."},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"deepseek-v4.1-flash","choices":[{"index":0,"delta":{"content":"Checking."},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"deepseek-v4.1-flash","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"run_command","arguments":"{\"command\":\"ls\"}"}}]},"finish_reason":null}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"deepseek-v4.1-flash","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
	`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"deepseek-v4.1-flash","choices":[],"usage":{"prompt_tokens":5,"completion_tokens":9,"total_tokens":14}}`,
	`data: [DONE]`,
}

func TestStreamKeepsTheModelsThinkingApartFromItsReply(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeEvents(w, thinkingReply...)
	}
	client := newClient(t, map[string]Provider{"opencode-go": {APIKey: "key-for-opencode", BaseURL: provider.server.URL}})

	text, end, err := finish(t, client, toolRequest("opencode-go/deepseek-v4.1-flash"))

	require.NoError(t, err)
	assert.Equal(t, "Checking.", text)
	require.NotNil(t, end)
	assert.Equal(t, "The owner wants a list. I will run ls.", end.Thinking)
	require.Len(t, end.ToolCalls, 1)
	assert.JSONEq(t, `{"command":"ls"}`, end.ToolCalls[0].Arguments)
}

func TestStreamYieldsTheModelsThinkingAsItArrives(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeEvents(w, thinkingReply...)
	}
	client := newClient(t, map[string]Provider{"opencode-go": {APIKey: "key-for-opencode", BaseURL: provider.server.URL}})

	var pieces []Piece
	for piece, err := range client.Stream(context.Background(), toolRequest("opencode-go/deepseek-v4.1-flash")) {
		require.NoError(t, err)
		if piece.End == nil {
			pieces = append(pieces, piece)
		}
	}

	assert.Equal(t, []Piece{{Thinking: "The owner wants a list. "}, {Thinking: "I will run ls."}, {Text: "Checking."}}, pieces)
}

func TestStreamSendsEarlierThinkingBackWithEveryAgentMessage(t *testing.T) {
	provider := newStandIn(t)
	client := newClient(t, map[string]Provider{"opencode-go": {APIKey: "key-for-opencode", BaseURL: provider.server.URL}})
	request := toolRequest("opencode-go/deepseek-v4.1-flash")
	request.Messages = []Message{
		{Role: RoleUser, Text: "What is here?"},
		{Role: RoleAssistant, Text: "Looking.", Thinking: "thought before the command", ToolCalls: []ToolCall{{ID: "call_0", Name: "run_command", Arguments: `{"command":"whoami"}`}}},
		{Role: RoleTool, ToolCallID: "call_0", Text: "jamjar-result"},
		{Role: RoleAssistant, Text: "You are jamjar.", Thinking: "thought before the answer"},
		{Role: RoleUser, Text: "And the folder?"},
		{Role: RoleAssistant, Text: "No thinking came with this one."},
		{Role: RoleUser, Text: "Go on."},
	}

	_, _, err := finish(t, client, request)
	require.NoError(t, err)

	requests := provider.requests()
	require.Len(t, requests, 1)
	var sent struct {
		Messages []struct {
			Role      string  `json:"role"`
			Content   string  `json:"content"`
			Reasoning *string `json:"reasoning_content"`
		} `json:"messages"`
	}
	require.NoError(t, json.Unmarshal([]byte(requests[0].body), &sent))
	thinking := map[string]*string{}
	for _, message := range sent.Messages {
		if message.Role == RoleAssistant {
			thinking[message.Content] = message.Reasoning
		}
	}
	require.Len(t, thinking, 3)
	require.NotNil(t, thinking["Looking."])
	assert.Equal(t, "thought before the command", *thinking["Looking."])
	require.NotNil(t, thinking["You are jamjar."])
	assert.Equal(t, "thought before the answer", *thinking["You are jamjar."])
	require.NotNil(t, thinking["No thinking came with this one."])
	assert.Equal(t, "none", *thinking["No thinking came with this one."])
}

func TestOnlyADeepSeekModelIsToldThatThinkingIsMissing(t *testing.T) {
	asked := Request{Messages: []Message{{Role: RoleAssistant, Text: "Hello"}}}
	for model, wanted := range map[string]bool{"deepseek/v4.1": true, "openrouter/DeepSeek/v4.1": true, "groq/other": false} {
		provider, name, _ := SplitModel(model)
		chat, err := chatRequest(provider, name, asked)
		require.NoError(t, err)
		assert.Equal(t, wanted, chat.Input[0].ChatAssistantMessage != nil, model)
	}
}

func TestAModelThatGoesQuietIsGivenUpOn(t *testing.T) {
	for name, before := range map[string][]string{"before its reply": nil, "halfway": openAIReply[:2]} {
		t.Run(name, func(t *testing.T) {
			provider := newStandIn(t)
			provider.reply = func(w http.ResponseWriter, r *http.Request) {
				if before != nil {
					w.Header().Set("Content-Type", "text/event-stream")
					writeEvents(w, before...)
				}
				<-r.Context().Done()
			}
			client := newClient(t, allThree(provider.server.URL))

			var failure error
			for _, err := range client.Stream(t.Context(), Request{Model: "openai/test-model", Patience: time.Second, Messages: []Message{{Role: RoleUser, Text: "Say hello"}}}) {
				failure = err
			}

			assert.Equal(t, &Error{Message: "the model said nothing for 1 seconds", Retryable: true}, failure)
		})
	}
}

func TestALongReplyIsNotCutOffWhileItIsStillBeingWritten(t *testing.T) {
	provider := newStandIn(t)
	provider.reply = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range openAIReply {
			writeEvents(w, event)
			time.Sleep(250 * time.Millisecond)
		}
	}
	client := newClient(t, allThree(provider.server.URL))

	answer, err := Text(client.Stream(t.Context(), Request{Model: "openai/test-model", Patience: time.Second, Messages: []Message{{Role: RoleUser, Text: "Say hello"}}}))

	require.NoError(t, err)
	assert.Equal(t, "Hello", answer)
}
