package outside

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aaronburt/jamjar/internal/store"
	"github.com/aaronburt/jamjar/internal/weblimits"
)

const (
	ServerWeb     = "web"
	ServerSandbox = "sandbox"

	CommandTool = "run_command"
	SiteTool    = "open_site"
	SearchTool  = "web_search"
	ReadTool    = "read_page"

	SwitchSetting = store.WebAccessSetting
	SwitchOff     = store.SwitchOff

	ReasonArgument = "reason"

	listTimeout  = 5 * time.Second
	timeForQueue = 2 * time.Minute

	reasonDescription = "Why the owner's request needs this call, in plain words and under 80 characters. A checker reads it, and the owner sees it as this step's line."
)

var (
	WebResults = store.Limit{Setting: "web_results", Start: 10, Least: 1, Most: 30}
	PageWait   = store.Limit{Setting: "page_seconds", Start: 30, Least: 5, Most: 120}
	PageText   = store.Limit{Setting: "page_text", Start: 24000, Least: 2000, Most: 200000}
)

type Settings = store.Settings

type Tool struct {
	Server      string
	Name        string
	Description string
	Parameters  json.RawMessage
}

type Config struct {
	Address    string
	Settings   Settings
	Classifier *Classifier
	Logger     *slog.Logger
}

type Gate struct {
	address    string
	settings   Settings
	classifier *Classifier
	logger     *slog.Logger
	client     *mcp.Client

	mu    sync.Mutex
	known []Tool
}

func New(config Config) *Gate {
	return &Gate{
		address:    config.Address,
		settings:   config.Settings,
		classifier: config.Classifier,
		logger:     config.Logger,
		client:     mcp.NewClient(&mcp.Implementation{Name: "jamjar-core", Version: "1"}, nil),
	}
}

func (g *Gate) Open(ctx context.Context, checked bool) (bool, error) {
	if checked {
		model, _, err := g.settings.Setting(ctx, ModelSetting)
		if err != nil || model == "" {
			return false, err
		}
	}
	value, _, err := g.settings.Setting(ctx, SwitchSetting)
	if err != nil {
		return false, err
	}
	return value != SwitchOff, nil
}

func (g *Gate) Tools(ctx context.Context, checked bool) ([]Tool, error) {
	open, err := g.Open(ctx, checked)
	if err != nil || !open {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.known != nil {
		return g.known, nil
	}
	known, err := g.list(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		g.logger.WarnContext(ctx, "the web server's tools could not be listed, so this model call goes without them", "error", err)
		return nil, nil
	}
	g.known = known
	return known, nil
}

func (g *Gate) Check(ctx context.Context, question Question) Verdict {
	return g.classifier.Check(ctx, question)
}

func (g *Gate) ChecksCommands(ctx context.Context) (bool, error) {
	rules, err := g.classifier.Rules(ctx)
	return rules.Commands, err
}

func (g *Gate) Call(ctx context.Context, tool string, arguments json.RawMessage) (string, bool) {
	result, err := g.call(ctx, tool, arguments)
	if err != nil {
		g.logger.WarnContext(ctx, "a call to the web server failed", "tool", tool, "error", err)
		return "The web server could not answer: " + err.Error(), true
	}
	var text strings.Builder
	for _, piece := range result.Content {
		if words, ok := piece.(*mcp.TextContent); ok {
			text.WriteString(words.Text)
		}
	}
	return text.String(), result.IsError
}

func (g *Gate) connect(ctx context.Context) (*mcp.ClientSession, error) {
	return g.client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: g.address, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
}

func (g *Gate) call(ctx context.Context, tool string, arguments json.RawMessage) (*mcp.CallToolResult, error) {
	limits, err := g.limits(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(limits.Seconds)*time.Second+timeForQueue)
	defer cancel()
	session, err := g.connect(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	return session.CallTool(ctx, &mcp.CallToolParams{Meta: limits.Meta(), Name: tool, Arguments: arguments})
}

func (g *Gate) limits(ctx context.Context) (limits weblimits.Limits, err error) {
	for _, each := range []struct {
		limit store.Limit
		into  *int
	}{{WebResults, &limits.Results}, {PageWait, &limits.Seconds}, {PageText, &limits.Characters}} {
		if *each.into, err = each.limit.In(ctx, g.settings); err != nil {
			return weblimits.Limits{}, err
		}
	}
	return limits, nil
}

func (g *Gate) list(ctx context.Context) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	session, err := g.connect(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	listed := []Tool{}
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		parameters, err := withReason(tool.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("tool %s: %w", tool.Name, err)
		}
		listed = append(listed, Tool{Server: ServerWeb, Name: tool.Name, Description: tool.Description, Parameters: parameters})
	}
	return listed, nil
}

func withReason(schema any) (json.RawMessage, error) {
	encoded, err := json.Marshal(schema)
	if err != nil {
		return nil, err
	}
	var object struct {
		Type       string                     `json:"type"`
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(encoded, &object); err != nil {
		return nil, err
	}
	if _, taken := object.Properties[ReasonArgument]; taken {
		return nil, errors.New("it already has an argument named reason")
	}
	if object.Properties == nil {
		object.Properties = map[string]json.RawMessage{}
	}
	description, err := json.Marshal(map[string]string{"type": "string", "description": reasonDescription})
	if err != nil {
		return nil, err
	}
	object.Properties[ReasonArgument] = description
	object.Required = append(object.Required, ReasonArgument)
	return json.Marshal(object)
}

func SplitReason(arguments json.RawMessage) (reason string, rest json.RawMessage, err error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(arguments, &object); err != nil {
		return "", nil, err
	}
	if err := json.Unmarshal(object[ReasonArgument], &reason); err != nil {
		return "", nil, err
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		return "", nil, errors.New("there is no reason")
	}
	delete(object, ReasonArgument)
	rest, err = json.Marshal(object)
	return reason, rest, err
}
