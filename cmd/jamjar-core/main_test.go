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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
)

func TestRunServesHealthzUntilCancelled(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	go func() {
		finished <- run(ctx, logger, listener, filepath.Join(t.TempDir(), "jamjar.db"), "http://localhost:8080", nil)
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

	err = run(context.Background(), logger, listener, filepath.Join(t.TempDir(), "missing", "jamjar.db"), "http://localhost:8080", nil)

	require.Error(t, err)
}

func TestRunFailsWhenThePublicAddressIsMissingOrMalformed(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	for _, publicURL := range []string{"", "jamjar.example.com"} {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)

		err = run(context.Background(), logger, listener, filepath.Join(t.TempDir(), "jamjar.db"), publicURL, nil)

		require.ErrorContains(t, err, "JAMJAR_PUBLIC_URL")
	}
}

func TestRunFailsWhenAModelProviderIsNotOneOfTheAgreedThree(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	providers := map[string]llm.Provider{"mistral": {APIKey: "key"}}

	err = run(context.Background(), logger, listener, filepath.Join(t.TempDir(), "jamjar.db"), "http://localhost:8080", providers)

	require.ErrorContains(t, err, "mistral")
}

func TestAJobStartedOverHTTPIsAnsweredByTheModelAndEndsAsDone(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []string{
			`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello from the model"},"finish_reason":null}]}`,
			`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"test-model","choices":[],"usage":{"prompt_tokens":40,"completion_tokens":4,"total_tokens":44}}`,
			`data: [DONE]`,
		} {
			fmt.Fprint(w, event+"\n\n")
		}
	}))
	defer provider.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	providers := map[string]llm.Provider{"openai": {APIKey: "test-key", BaseURL: provider.URL}}
	go func() {
		finished <- run(ctx, logger, listener, filepath.Join(t.TempDir(), "jamjar.db"), "http://localhost:8080", providers)
	}()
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
	status, answer = send(http.MethodPost, "/api/jobs", `{"message":"Say hello"}`)
	require.Equal(t, http.StatusCreated, status, answer)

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
	require.Len(t, read.Messages, 2)
	assert.Equal(t, "agent", read.Messages[1].Role)
	assert.Equal(t, "Hello from the model", read.Messages[1].Text)
	assert.Equal(t, 40, read.Messages[1].InputTokens)
	assert.Equal(t, 4, read.Messages[1].OutputTokens)

	client.CloseIdleConnections()
	cancel()
	select {
	case err := <-finished:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("run did not stop after cancel")
	}
}
