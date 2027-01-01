package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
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
