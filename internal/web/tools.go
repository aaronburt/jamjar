package web

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxPageCharacters = 32000
	maxTextCharacters = 24000

	searchDescription = "Search the web. Returns up to 10 results, each with a title, an address and a short extract. Use read_page to read one in full."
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
	Search  func(ctx context.Context, words string) ([]Found, error)
	Read    func(ctx context.Context, address string) (Page, error)
	Logger  *slog.Logger
}

func NewTools(config Config) http.Handler {
	server := mcp.NewServer(&mcp.Implementation{Name: "jamjar-web", Version: config.Version}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "web_search", Description: searchDescription},
		func(ctx context.Context, _ *mcp.CallToolRequest, input searchInput) (*mcp.CallToolResult, any, error) {
			if strings.TrimSpace(input.Words) == "" {
				return nil, nil, fmt.Errorf("words must not be empty")
			}
			found, err := config.Search(ctx, input.Words)
			if err != nil {
				config.Logger.WarnContext(ctx, "search failed", "error", err)
				return nil, nil, err
			}
			return textResult(describeFound(found)), nil, nil
		})
	mcp.AddTool(server, &mcp.Tool{Name: "read_page", Description: readDescription},
		func(ctx context.Context, _ *mcp.CallToolRequest, input readInput) (*mcp.CallToolResult, any, error) {
			page, err := config.Read(ctx, input.Address)
			if err != nil {
				config.Logger.WarnContext(ctx, "page reading failed", "error", err)
				return nil, nil, err
			}
			return textResult(describePage(page)), nil, nil
		})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, Logger: config.Logger})
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func describeFound(found []Found) string {
	if len(found) == 0 {
		return "The search found nothing."
	}
	var text strings.Builder
	for i, result := range found {
		fmt.Fprintf(&text, "%d. %s\n%s\n%s\n\n", i+1, result.Title, result.Address, result.Extract)
	}
	return cut(strings.TrimSpace(text.String()), maxPageCharacters)
}

func describePage(page Page) string {
	var text strings.Builder
	fmt.Fprintf(&text, "Title: %s\nAddress: %s\n", page.Title, page.Address)
	if page.Status >= http.StatusBadRequest {
		fmt.Fprintf(&text, "The site answered with error %d.\n", page.Status)
	}
	body := strings.TrimSpace(page.Text)
	if body == "" {
		body = "(no visible text)"
	}
	fmt.Fprintf(&text, "\n%s\n", cut(body, maxTextCharacters))
	if len(page.Links) > 0 {
		text.WriteString("\nLinks:\n")
		for _, link := range page.Links {
			fmt.Fprintf(&text, "- %s: %s\n", link.Text, link.Address)
		}
	}
	return cut(strings.TrimSpace(text.String()), maxPageCharacters)
}

func cut(text string, limit int) string {
	characters := []rune(text)
	if len(characters) <= limit {
		return text
	}
	note := fmt.Sprintf("\n[%d more characters left out]", len(characters)-limit)
	return string(characters[:limit-len(note)-1]) + note
}
