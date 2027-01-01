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
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	KeyVariable = "JAMJAR_SANDBOX_KEY"
	Port        = "8081"
	MaxSeconds  = 3600
	MaxOutput   = 1 << 20
	MaxFileSize = 1_000_000_000

	keyLength         = 64
	connectTimeout    = 5 * time.Second
	maxReasonLength   = 1 << 10
	bearerTokenPrefix = "Bearer "
)

type Command struct {
	JobID   int64  `json:"job_id"`
	Command string `json:"command"`
	Seconds int    `json:"seconds"`
	Pass    string `json:"pass,omitempty"`
}

type File struct {
	JobID int64
	Name  string
	Size  int64
}

type AddedFile struct {
	Name string `json:"name"`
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
	request.Header.Set("Content-Type", "application/json")
	answer, err := c.send(request, "command")
	if err != nil {
		return Result{}, err
	}
	defer answer.Close()
	return readResult(answer, output)
}

func (c *Client) AddFile(ctx context.Context, file File, content io.Reader) (string, error) {
	where := url.Values{"job_id": {strconv.FormatInt(file.JobID, 10)}, "name": {file.Name}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.address+"/files?"+where.Encode(), io.NopCloser(content))
	if err != nil {
		return "", fmt.Errorf("address the sandbox: %w", err)
	}
	request.ContentLength = file.Size
	if file.Size == 0 {
		request.Body = http.NoBody
	}
	answer, err := c.send(request, "file")
	if err != nil {
		return "", err
	}
	defer answer.Close()
	var added AddedFile
	if err := json.NewDecoder(answer).Decode(&added); err != nil {
		return "", fmt.Errorf("the sandbox stopped answering before the file was added: %w", err)
	}
	return added.Name, nil
}

func (c *Client) RemoveFolder(ctx context.Context, jobID int64) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.address+"/folders/"+strconv.FormatInt(jobID, 10), http.NoBody)
	if err != nil {
		return fmt.Errorf("address the sandbox: %w", err)
	}
	answer, err := c.send(request, "removal of a folder")
	if err != nil {
		return err
	}
	return answer.Close()
}

func (c *Client) send(request *http.Request, what string) (io.ReadCloser, error) {
	request.Header.Set("Authorization", Authorization(c.key))
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("the sandbox could not be reached: %w", err)
	}
	if response.StatusCode == http.StatusOK {
		return response.Body, nil
	}
	defer response.Body.Close()
	reason, err := io.ReadAll(io.LimitReader(response.Body, maxReasonLength))
	if err != nil {
		return nil, fmt.Errorf("the sandbox refused the %s with status %d: %w", what, response.StatusCode, err)
	}
	return nil, fmt.Errorf("the sandbox refused the %s: %s", what, strings.TrimSpace(string(reason)))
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
