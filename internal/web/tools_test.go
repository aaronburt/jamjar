package web_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/web"
	"github.com/aaronburt/jamjar/internal/weblimits"
)

var limits = weblimits.Limits{Results: 10, Seconds: 30, Characters: 24000}

func callTool(t *testing.T, config web.Config, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	config.Logger = quiet()
	tools := httptest.NewServer(web.NewTools(config))
	t.Cleanup(tools.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: tools.URL}, nil)
	require.NoError(t, err)
	defer func() { _ = session.Close() }()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Meta: limits.Meta(), Name: name, Arguments: arguments})
	require.NoError(t, err)
	require.Len(t, result.Content, 1)
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func searchProgram(t *testing.T, status int, answer string) *web.Searcher {
	t.Helper()
	program := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/search", r.URL.Path)
		assert.Equal(t, "json", r.URL.Query().Get("format"))
		assert.Equal(t, "jam & bread", r.URL.Query().Get("q"))
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(program.Close)
	return web.NewSearcher(program.URL)
}

func TestSearchGivesTenResults(t *testing.T) {
	results := make([]string, 12)
	for i := range results {
		results[i] = fmt.Sprintf(`{"title":"Title %d","url":"https://example.com/%d","content":"Extract %d"}`, i+1, i+1, i+1)
	}
	program := searchProgram(t, http.StatusOK, `{"results":[`+strings.Join(results, ",")+`],"unresponsive_engines":[["google","CAPTCHA"]]}`)
	text, failed := callTool(t, web.Config{Search: program.Search}, "web_search", map[string]any{"words": "jam & bread"})
	assert.False(t, failed)
	assert.Contains(t, text, "1. Title 1\nhttps://example.com/1\nExtract 1")
	assert.Contains(t, text, "10. Title 10")
	assert.NotContains(t, text, "Title 11")
}

func TestSearchSaysWhatWentWrong(t *testing.T) {
	for answer, want := range map[string]string{
		`{"results":[],"unresponsive_engines":[["google","CAPTCHA"],["brave","timeout"]]}`: "no search engine answered (google: CAPTCHA, brave: timeout)",
		`not json`: "read the search program's answer",
	} {
		text, failed := callTool(t, web.Config{Search: searchProgram(t, http.StatusOK, answer).Search}, "web_search", map[string]any{"words": "jam & bread"})
		assert.True(t, failed)
		assert.Contains(t, text, want)
	}
	text, failed := callTool(t, web.Config{Search: searchProgram(t, http.StatusForbidden, "").Search}, "web_search", map[string]any{"words": "jam & bread"})
	assert.True(t, failed)
	assert.Contains(t, text, "403 Forbidden")

	text, failed = callTool(t, web.Config{Search: searchProgram(t, http.StatusOK, `{"results":[]}`).Search}, "web_search", map[string]any{"words": "jam & bread"})
	assert.False(t, failed)
	assert.Equal(t, "The search found nothing.", text)
}

func TestPageTextIsCutButKeepsItsLinks(t *testing.T) {
	read := func(_ context.Context, address string, wait time.Duration) (web.Page, error) {
		assert.Equal(t, 30*time.Second, wait)
		return web.Page{
			Title: "Long", Address: address, Status: http.StatusNotFound,
			Text:  strings.Repeat("é", 40000),
			Links: []web.Link{{Address: "https://example.com/next", Text: "Next"}},
		}, nil
	}
	text, failed := callTool(t, web.Config{Read: read}, "read_page", map[string]any{"address": "https://example.com/"})
	assert.False(t, failed)
	assert.LessOrEqual(t, len([]rune(text)), 32000)
	assert.Contains(t, text, "Title: Long\nAddress: https://example.com/\nThe site answered with error 404.")
	assert.Contains(t, text, "[16000 more characters left out]")
	assert.Contains(t, text, "- Next: https://example.com/next")
}

func TestAPageThatCannotBeReadIsAFailedResult(t *testing.T) {
	read := func(context.Context, string, time.Duration) (web.Page, error) {
		return web.Page{}, errors.New("the page is shut")
	}
	text, failed := callTool(t, web.Config{Read: read}, "read_page", map[string]any{"address": "https://example.com/"})
	assert.True(t, failed)
	assert.Equal(t, "the page is shut", text)
}

func TestACallWithoutItsLimitsIsRefused(t *testing.T) {
	_, err := weblimits.From(nil)
	assert.EqualError(t, err, "the call came without its limits")
}
