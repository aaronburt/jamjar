package outside

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/weblimits"
)

type searchInput struct {
	Words string `json:"words"`
}

func webServer(t *testing.T) (address string, requests *atomic.Int64) {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "web_search", Description: "Search the web."},
		func(_ context.Context, call *mcp.CallToolRequest, input searchInput) (*mcp.CallToolResult, any, error) {
			if input.Words == "fail" {
				return nil, nil, errors.New("no engine answered")
			}
			if input.Words == "limits" {
				limits, err := weblimits.From(call.Params.Meta)
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprint(limits)}}}, nil, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "found " + input.Words}}}, nil, nil
		})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	requests = &atomic.Int64{}
	listening := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(listening.Close)
	return listening.URL, requests
}

func newGate(address string, changed fakeSettings) *Gate {
	settings := withModel(changed)
	return New(Config{Address: address, Settings: settings, Classifier: NewClassifier(&fakeModel{}, settings, quiet), Logger: quiet})
}

func TestEveryToolAsksForAReason(t *testing.T) {
	address, _ := webServer(t)

	tools, err := newGate(address, nil).Tools(context.Background(), true)

	require.NoError(t, err)
	require.Len(t, tools, 1)
	assert.Equal(t, ServerWeb, tools[0].Server)
	assert.Equal(t, "web_search", tools[0].Name)
	assert.Equal(t, "Search the web.", tools[0].Description)
	var schema struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	require.NoError(t, json.Unmarshal(tools[0].Parameters, &schema))
	assert.Contains(t, schema.Properties, "words")
	assert.Contains(t, schema.Properties, "reason")
	assert.ElementsMatch(t, []string{"words", "reason"}, schema.Required)
}

func TestACallAnswersWithTheServersTextOrItsFailure(t *testing.T) {
	address, _ := webServer(t)
	gate := newGate(address, nil)

	output, failed := gate.Call(context.Background(), "web_search", json.RawMessage(`{"words":"rain"}`))
	assert.Equal(t, "found rain", output)
	assert.False(t, failed)

	output, failed = gate.Call(context.Background(), "web_search", json.RawMessage(`{"words":"fail"}`))
	assert.Contains(t, output, "no engine answered")
	assert.True(t, failed)
}

func TestACallCarriesTheOwnersLimitsBesideItsArguments(t *testing.T) {
	address, _ := webServer(t)
	gate := newGate(address, fakeSettings{WebResults.Setting: "30", PageWait.Setting: "5"})

	output, failed := gate.Call(t.Context(), "web_search", json.RawMessage(`{"words":"limits"}`))

	assert.False(t, failed)
	assert.Equal(t, "{30 5 24000}", output)
}

func TestWebAccessNeedsAClassifierAndItsSwitchOn(t *testing.T) {
	address, requests := webServer(t)
	for name, gate := range map[string]*Gate{
		"switched off":  newGate(address, fakeSettings{SwitchSetting: SwitchOff}),
		"no classifier": New(Config{Address: address, Settings: fakeSettings{}, Logger: quiet}),
	} {
		open, err := gate.Open(context.Background(), true)
		require.NoError(t, err)
		assert.False(t, open, name)
		tools, err := gate.Tools(context.Background(), true)
		require.NoError(t, err)
		assert.Empty(t, tools, name)
	}
	assert.Zero(t, requests.Load())
}

func TestAWebServerThatIsDownLeavesItsToolsOutUntilItIsBack(t *testing.T) {
	address, _ := webServer(t)
	gate := newGate("http://127.0.0.1:1", nil)

	tools, err := gate.Tools(context.Background(), true)
	require.NoError(t, err)
	assert.Empty(t, tools)
	_, failed := gate.Call(context.Background(), "web_search", json.RawMessage(`{"words":"rain"}`))
	assert.True(t, failed)

	gate.address = address
	tools, err = gate.Tools(context.Background(), true)
	require.NoError(t, err)
	assert.Len(t, tools, 1)
}

func TestTheReasonIsTakenOutOfTheArguments(t *testing.T) {
	reason, arguments, err := SplitReason(json.RawMessage(`{"words":"rain","reason":" Find it "}`))
	require.NoError(t, err)
	assert.Equal(t, "Find it", reason)
	assert.JSONEq(t, `{"words":"rain"}`, string(arguments))

	for _, bad := range []string{`{"words":"rain"}`, `{"reason":""}`, `{"reason":" "}`, `{"reason":5}`, `[]`} {
		_, _, err := SplitReason(json.RawMessage(bad))
		assert.Error(t, err, bad)
	}
}

func TestAChatWithItsSafetyCheckOffNeedsNoModelForIt(t *testing.T) {
	settings := fakeSettings{}
	gate := New(Config{Address: "http://127.0.0.1:1", Settings: settings, Logger: quiet})
	open, err := gate.Open(context.Background(), false)
	require.NoError(t, err)
	assert.True(t, open)
	open, err = gate.Open(context.Background(), true)
	require.NoError(t, err)
	assert.False(t, open)
	settings[SwitchSetting] = SwitchOff
	open, err = gate.Open(context.Background(), false)
	require.NoError(t, err)
	assert.False(t, open)
}
