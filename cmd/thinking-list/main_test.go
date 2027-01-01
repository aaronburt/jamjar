package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/thinking"
)

func serving(t *testing.T, models int) *httptest.Server {
	t.Helper()
	rows := make([]string, 0, models)
	for number := range models {
		rows = append(rows, fmt.Sprintf(`"openai/model-%d":{"provider":"openai","supports_reasoning":true}`, number))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "{"+strings.Join(rows, ",")+"}")
	}))
	t.Cleanup(server.Close)
	return server
}

func TestUpdateSavesTheListWithItsHash(t *testing.T) {
	folder := t.TempDir()

	require.NoError(t, update(context.Background(), serving(t, 1500).URL, folder))

	file, err := os.ReadFile(filepath.Join(folder, "list.json"))
	require.NoError(t, err)
	hash, err := os.ReadFile(filepath.Join(folder, "list.sha256"))
	require.NoError(t, err)
	list, err := thinking.Read(file, string(hash))
	require.NoError(t, err)
	assert.Equal(t, 1500, list.Size())
}

func TestUpdateLeavesTheListAloneWhenTheSourceIsNotTrusted(t *testing.T) {
	folder := t.TempDir()

	require.ErrorContains(t, update(context.Background(), serving(t, 20).URL, folder), "too few")
	require.ErrorContains(t, update(context.Background(), serving(t, 1500).URL+"/moved", folder), "another address")

	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestUpdateWritesNothingWhenNoModelChanged(t *testing.T) {
	current, err := thinking.Load()
	require.NoError(t, err)
	rows := map[string]map[string]any{}
	theirs := map[string]string{"fireworks": "fireworks_ai", "cohere": "cohere_chat", "vllm": "hosted_vllm"}
	for provider, models := range current.Providers {
		for name, model := range models {
			upstream := provider
			if renamed, ok := theirs[provider]; ok {
				upstream = renamed
			}
			rows[upstream+"/"+name] = map[string]any{
				"provider": upstream, "supports_reasoning": true, "reasoning_effort_levels": model.Levels,
				"supports_reasoning_disable": model.Off, "default_reasoning_effort": model.Default,
			}
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(rows))
	}))
	t.Cleanup(server.Close)
	folder := t.TempDir()

	require.NoError(t, update(context.Background(), server.URL, folder))

	left, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, left)
}
