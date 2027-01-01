package sandbox

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	KeyVariable    = "JAMJAR_SANDBOX_KEY"
	Port           = "8081"
	CommandTimeout = 120 * time.Second
	MaxOutput      = 1 << 20

	keyLength         = 64
	connectTimeout    = 5 * time.Second
	maxReasonLength   = 1 << 10
	bearerTokenPrefix = "Bearer "
)

type Command struct {
	JobID   int64  `json:"job_id"`
	Command string `json:"command"`
}

type Line struct {
	Output    string `json:"output,omitempty"`
	ExitCode  *int   `json:"exit_code,omitempty"`
	TimedOut  bool   `json:"timed_out,omitempty"`
	OutputCut bool   `json:"output_cut,omitempty"`
}

func (l Line) Closes() bool {
	return l.ExitCode != nil || l.TimedOut
}

type Result struct {
	Output    string
	ExitCode  int
	TimedOut  bool
	OutputCut bool
}

type Client struct {
	address string
	key     string
	http    *http.Client
}

func CheckKey(key string) error {
	if _, err := hex.DecodeString(key); err != nil || len(key) != keyLength {
		return fmt.Errorf("%s must be %d hex characters: run ./scripts/setup.sh to write one", KeyVariable, keyLength)
	}
	return nil
}

func Authorization(key string) string {
	return bearerTokenPrefix + key
}

func NewClient(address, key string) *Client {
	dialer := &net.Dialer{Timeout: connectTimeout}
	return &Client{
		address: address,
		key:     key,
		http:    &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext}},
	}
}

func (c *Client) Run(ctx context.Context, command Command, output func(text string)) (Result, error) {
	body, err := json.Marshal(command)
	if err != nil {
		return Result{}, fmt.Errorf("encode command: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address+"/commands", bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("address the sandbox: %w", err)
	}
	request.Header.Set("Authorization", Authorization(c.key))
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return Result{}, fmt.Errorf("the sandbox could not be reached: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		reason, err := io.ReadAll(io.LimitReader(response.Body, maxReasonLength))
		if err != nil {
			return Result{}, fmt.Errorf("the sandbox refused the command with status %d: %w", response.StatusCode, err)
		}
		return Result{}, fmt.Errorf("the sandbox refused the command: %s", strings.TrimSpace(string(reason)))
	}
	return readResult(response.Body, output)
}

func readResult(answer io.Reader, output func(text string)) (Result, error) {
	var printed strings.Builder
	lines := json.NewDecoder(answer)
	for {
		var line Line
		if err := lines.Decode(&line); err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return Result{}, fmt.Errorf("the sandbox stopped answering before the command ended: %w", err)
		}
		if line.Output != "" {
			printed.WriteString(line.Output)
			output(line.Output)
		}
		if !line.Closes() {
			continue
		}
		result := Result{Output: printed.String(), TimedOut: line.TimedOut, OutputCut: line.OutputCut}
		if line.ExitCode != nil {
			result.ExitCode = *line.ExitCode
		}
		return result, nil
	}
}
