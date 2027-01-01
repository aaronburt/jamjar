package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/sandbox"
)

const sandboxKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func settingsFor(t *testing.T) settings {
	t.Helper()
	return settings{
		databasePath:   filepath.Join(t.TempDir(), "jamjar.db"),
		publicURL:      "http://localhost:8080",
		sandboxAddress: "http://127.0.0.1:1",
		sandboxKey:     sandboxKey,
	}
}

func TestRunServesHealthzUntilCancelled(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	go func() {
		finished <- run(ctx, logger, listener, settingsFor(t))
	}()

	url := "http://" + listener.Addr().String() + "/healthz"
	var response *http.Response
	require.Eventually(t, func() bool {
		response, err = http.Get(url)
		return err == nil
	}, 5*time.Second, 20*time.Millisecond)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	assert.Equal(t, http.StatusOK, response.StatusCode)
	assert.Equal(t, "ok\n", string(body))

	cancel()
	select {
	case err := <-finished:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("run did not stop after cancel")
	}
}

func TestRunFailsWhenTheDatabaseCannotBeOpened(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	wrong := settingsFor(t)
	wrong.databasePath = filepath.Join(t.TempDir(), "missing", "jamjar.db")

	err = run(context.Background(), logger, listener, wrong)

	require.Error(t, err)
}

func TestRunFailsWhenThePublicAddressIsMissingOrMalformed(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	for _, publicURL := range []string{"", "jamjar.example.com"} {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)

		wrong := settingsFor(t)
		wrong.publicURL = publicURL

		err = run(context.Background(), logger, listener, wrong)

		require.ErrorContains(t, err, "JAMJAR_PUBLIC_URL")
	}
}

func TestRunFailsWhenAModelProviderIsNotOneJamJarSupports(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	wrong := settingsFor(t)
	wrong.providers = map[string]llm.Provider{"made-up": {APIKey: "key"}}

	err = run(context.Background(), logger, listener, wrong)

	require.ErrorContains(t, err, "made-up")
}

func TestRunFailsWithoutAProperSandboxKey(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	wrong := settingsFor(t)
	wrong.sandboxKey = "short"

	err = run(context.Background(), logger, listener, wrong)

	require.ErrorContains(t, err, "JAMJAR_SANDBOX_KEY")
}

func TestListenRefusesToOpenAPortOnEveryNetwork(t *testing.T) {
	for _, address := range []string{"", ":8080", "0.0.0.0:0", "[::]:0", "127.0.0.1"} {
		_, err := listen(address)
		require.ErrorContains(t, err, "JAMJAR_LISTEN_ADDRESS", address)
	}

	listener, err := listen("localhost:0")

	require.NoError(t, err)
	assert.True(t, listener.Addr().(*net.TCPAddr).IP.IsLoopback())
	require.NoError(t, listener.Close())
}

func TestAJobStartedOverHTTPRunsACommandInTheSandboxAndEndsAsDone(t *testing.T) {
	var modelCalls atomic.Int64
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		delta, reason := `{"role":"assistant","content":"There is one file."}`, "stop"
		if modelCalls.Add(1) == 1 {
			delta, reason = `{"role":"assistant","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"run_command","arguments":"{\"command\":\"ls\"}"}}]}`, "tool_calls"
		}
		for _, event := range []string{
			`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":` + delta + `,"finish_reason":null}]}`,
			`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{},"finish_reason":"` + reason + `"}]}`,
			`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[],"usage":{"prompt_tokens":40,"completion_tokens":4,"total_tokens":44}}`,
			`data: [DONE]`,
		} {
			fmt.Fprint(w, event+"\n\n")
		}
	}))
	defer provider.Close()
	helper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		command, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != sandbox.Authorization(sandboxKey) || string(command) != `{"job_id":1,"command":"ls"}` {
			http.Error(w, "unexpected command: "+string(command), http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"output":"a.txt\n"}`+"\n"+`{"exit_code":0}`+"\n")
	}))
	defer helper.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	linked := settingsFor(t)
	linked.providers = map[string]llm.Provider{"openai": {APIKey: "test-key", BaseURL: provider.URL}}
	linked.sandboxAddress = helper.URL
	go func() { finished <- run(ctx, logger, listener, linked) }()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	base := "http://" + listener.Addr().String()
	send := func(method, path, body string) (int, string) {
		request, err := http.NewRequest(method, base+path, strings.NewReader(body))
		require.NoError(t, err)
		response, err := client.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		answer, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		return response.StatusCode, string(answer)
	}
	require.Eventually(t, func() bool {
		response, err := client.Get(base + "/healthz")
		if err != nil {
			return false
		}
		return response.Body.Close() == nil
	}, 5*time.Second, 20*time.Millisecond)

	status, answer := send(http.MethodPut, "/api/password", `{"new_password":"correct horse battery"}`)
	require.Equal(t, http.StatusOK, status, answer)
	status, answer = send(http.MethodPut, "/api/settings", `{"default_model":"openai/test-model"}`)
	require.Equal(t, http.StatusOK, status, answer)
	watching, cancelWatching := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWatching()
	page, _, err := websocket.Dial(watching, "ws://"+listener.Addr().String()+"/api/live", &websocket.DialOptions{HTTPClient: client})
	require.NoError(t, err)
	defer func() { _ = page.CloseNow() }()

	status, answer = send(http.MethodPost, "/api/jobs", `{"message":"What is here?"}`)
	require.Equal(t, http.StatusCreated, status, answer)

	var watched []string
	for len(watched) == 0 || watched[len(watched)-1] != "job done" {
		var event struct {
			Type string `json:"type"`
			Job  struct {
				Status string `json:"status"`
			} `json:"job"`
			Message struct {
				Role string `json:"role"`
			} `json:"message"`
			Source string `json:"source"`
			Text   string `json:"text"`
		}
		require.NoError(t, wsjson.Read(watching, page, &event), "after %q", watched)
		watched = append(watched, strings.TrimSpace(event.Type+" "+event.Job.Status+event.Message.Role+event.Source+" "+event.Text))
	}
	assert.Contains(t, watched, "live command a.txt")
	assert.Contains(t, watched, "live reply There is one file.")
	assert.Contains(t, watched, "message tool")
	require.NoError(t, page.Close(websocket.StatusNormalClosure, ""))

	var read struct {
		Job struct {
			Status string `json:"status"`
		} `json:"job"`
		Messages []struct {
			Role         string `json:"role"`
			Text         string `json:"text"`
			InputTokens  int    `json:"input_tokens"`
			OutputTokens int    `json:"output_tokens"`
		} `json:"messages"`
	}
	require.Eventually(t, func() bool {
		status, answer = send(http.MethodGet, "/api/jobs/1", "")
		require.Equal(t, http.StatusOK, status, answer)
		require.NoError(t, json.Unmarshal([]byte(answer), &read))
		return read.Job.Status == "done"
	}, 5*time.Second, 20*time.Millisecond, answer)
	require.Len(t, read.Messages, 4)
	assert.Equal(t, "agent", read.Messages[1].Role)
	assert.Equal(t, 40, read.Messages[1].InputTokens)
	assert.Equal(t, 4, read.Messages[1].OutputTokens)
	assert.Equal(t, "tool", read.Messages[2].Role)
	assert.Equal(t, "a.txt\n", read.Messages[2].Text)
	assert.Equal(t, "agent", read.Messages[3].Role)
	assert.Equal(t, "There is one file.", read.Messages[3].Text)

	client.CloseIdleConnections()
	cancel()
	select {
	case err := <-finished:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("run did not stop after cancel")
	}
}

func TestRunFailsWhenTheClassifierModelCannotBeUsed(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	for _, model := range []string{"small", "openai/", "gemini/small"} {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		wrong := settingsFor(t)
		wrong.providers = map[string]llm.Provider{"openai": {APIKey: "key"}}
		wrong.classifier = model

		err = run(context.Background(), logger, listener, wrong)

		require.ErrorContains(t, err, "JAMJAR_CLASSIFIER_MODEL", model)
	}
}
