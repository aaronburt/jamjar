package web

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aaronburt/jamjar/internal/weblimits"
)

const (
	roomForLinks = 8000

	searchDescription = "Search the web. Returns the best results, each with a title, an address and a short extract. Use read_page to read one in full."
	readDescription   = "Open one web page in a browser and read its text and links. It cannot sign in, press buttons or read PDFs."
)

type searchInput struct {
	Words string `json:"words" jsonschema:"The words to search for"`
}

type readInput struct {
	Address string `json:"address" jsonschema:"The page's whole address, starting with http:// or https://"`
}

type Config struct {
	Version string
	Search  func(ctx context.Context, words string, most int) ([]Found, error)
	Read    func(ctx context.Context, address string, wait time.Duration) (Page, error)
	Logger  *slog.Logger
}

func NewTools(config Config) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "jamjar-web", Version: config.Version}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "web_search", Description: searchDescription},
		func(ctx context.Context, call *mcp.CallToolRequest, input searchInput) (*mcp.CallToolResult, any, error) {
			limits, err := weblimits.From(call.Params.Meta)
			if err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(input.Words) == "" {
				return nil, nil, fmt.Errorf("words must not be empty")
			}
			found, err := config.Search(ctx, input.Words, limits.Results)
			if err != nil {
				config.Logger.WarnContext(ctx, "search failed", "error", err)
				return nil, nil, err
			}
			return textResult(describeFound(found, limits.Characters+roomForLinks)), nil, nil
		})
	mcp.AddTool(server, &mcp.Tool{Name: "read_page", Description: readDescription},
		func(ctx context.Context, call *mcp.CallToolRequest, input readInput) (*mcp.CallToolResult, any, error) {
			limits, err := weblimits.From(call.Params.Meta)
			if err != nil {
				return nil, nil, err
			}
			page, err := config.Read(ctx, input.Address, time.Duration(limits.Seconds)*time.Second)
			if err != nil {
				config.Logger.WarnContext(ctx, "page reading failed", "error", err)
				return nil, nil, err
			}
			return textResult(describePage(page, limits.Characters)), nil, nil
		})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, Logger: config.Logger})
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func describeFound(found []Found, most int) string {
	if len(found) == 0 {
		return "The search found nothing."
	}
	var text strings.Builder
	for i, result := range found {
		fmt.Fprintf(&text, "%d. %s\n%s\n%s\n\n", i+1, result.Title, result.Address, result.Extract)
	}
	return cut(strings.TrimSpace(text.String()), most)
}

func describePage(page Page, most int) string {
	var text strings.Builder
	fmt.Fprintf(&text, "Title: %s\nAddress: %s\n", page.Title, page.Address)
	if page.Status >= http.StatusBadRequest {
		fmt.Fprintf(&text, "The site answered with error %d.\n", page.Status)
	}
	body := strings.TrimSpace(page.Text)
	if body == "" {
		body = "(no visible text)"
	}
	fmt.Fprintf(&text, "\n%s\n", cut(body, most))
	if len(page.Links) > 0 {
		text.WriteString("\nLinks:\n")
		for _, link := range page.Links {
			fmt.Fprintf(&text, "- %s: %s\n", link.Text, link.Address)
		}
	}
	return cut(strings.TrimSpace(text.String()), most+roomForLinks)
}

func cut(text string, limit int) string {
	characters := []rune(text)
	if len(characters) <= limit {
		return text
	}
	note := fmt.Sprintf("\n[%d more characters left out]", len(characters)-limit)
	return string(characters[:limit-len(note)-1]) + note
}
