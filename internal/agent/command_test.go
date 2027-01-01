package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/sandbox"
)

type fakeSandbox struct {
	commands []sandbox.Command
	result   sandbox.Result
	err      error
}

func (f *fakeSandbox) Run(_ context.Context, command sandbox.Command, output func(text string)) (sandbox.Result, error) {
	output(f.result.Output)
	f.commands = append(f.commands, command)
	return f.result, f.err
}

type fakeSettings map[string]string

func (f fakeSettings) Setting(_ context.Context, key string) (string, bool, error) {
	value, set := f[key]
	return value, set, nil
}

type fakePasses struct{}

func (fakePasses) Pass(_ context.Context, jobID int64, lasts time.Duration) (string, error) {
	return fmt.Sprintf("pass for %d, %s", jobID, lasts), nil
}

func ignoreOutput(string) {}

func TestTheCommandToolIsDescribedInTheApprovedWords(t *testing.T) {
	tool := CommandTool(&fakeSandbox{}, fakeSettings{}, fakePasses{})

	assert.Equal(t, "run_command", tool.Name)
	assert.Equal(t, "Run a shell command in this job's own folder inside the sandbox, a Linux machine with no internet. Returns what the command printed and its exit code.", tool.Description)
	assert.JSONEq(t, `{"type":"object","properties":{"command":{"type":"string"},"description":{"type":"string","description":"What this command is for, in plain words and under 80 characters, such as \"List the photos by year\". The owner sees it as this step's line."}},"required":["command","description"]}`, string(tool.Parameters))
}

func TestTheCommandToolRunsTheCommandForItsJobAndWritesTheResult(t *testing.T) {
	for name, example := range map[string]struct {
		result sandbox.Result
		want   Result
	}{
		"success":              {sandbox.Result{Output: "a.txt\n"}, Result{Output: "a.txt\n"}},
		"nothing printed":      {sandbox.Result{}, Result{Output: "(no output)"}},
		"failure":              {sandbox.Result{Output: "no such file\n", ExitCode: 2}, Result{Output: "no such file\nexit code 2", Failed: true}},
		"failure mid-line":     {sandbox.Result{Output: "oops", ExitCode: 1}, Result{Output: "oops\nexit code 1", Failed: true}},
		"silent failure":       {sandbox.Result{ExitCode: 1}, Result{Output: "(no output)\nexit code 1", Failed: true}},
		"timed out":            {sandbox.Result{Output: "working\n", TimedOut: true}, Result{Output: "working\ntimed out after 90 seconds", Failed: true}},
		"too much output":      {sandbox.Result{Output: "aaaa", OutputCut: true}, Result{Output: "aaaa\n[output past 1 MB left out]"}},
		"too much and failing": {sandbox.Result{Output: "aaaa", OutputCut: true, ExitCode: 9}, Result{Output: "aaaa\n[output past 1 MB left out]\nexit code 9", Failed: true}},
	} {
		helper := &fakeSandbox{result: example.result}

		var printed string
		got, err := CommandTool(helper, fakeSettings{"command_seconds": "90"}, fakePasses{}).Run(context.Background(), 7, json.RawMessage(`{"command":"ls"}`), func(text string) { printed += text })

		require.NoError(t, err, name)
		assert.Equal(t, example.want, got, name)
		assert.Equal(t, example.result.Output, printed, name)
		assert.Equal(t, []sandbox.Command{{JobID: 7, Command: "ls", Seconds: 90, Pass: "pass for 7, 1m30s"}}, helper.commands, name)
	}
}

func TestTheCommandToolTellsTheModelWhenTheCommandIsMissing(t *testing.T) {
	for _, arguments := range []string{`{}`, `{"command":""}`, `{"command":"  "}`, `{"command":5}`, `{"cmd":"ls"}`} {
		helper := &fakeSandbox{}

		got, err := CommandTool(helper, fakeSettings{"command_seconds": "90"}, fakePasses{}).Run(context.Background(), 7, json.RawMessage(arguments), ignoreOutput)

		require.NoError(t, err, arguments)
		assert.Equal(t, Result{Output: "This tool needs the argument command, holding the command to run as text.", Failed: true}, got, arguments)
		assert.Empty(t, helper.commands, arguments)
	}
}

func TestTheCommandToolFailsWhenTheSandboxDoes(t *testing.T) {
	_, err := CommandTool(&fakeSandbox{err: errors.New("the sandbox could not be reached")}, fakeSettings{}, fakePasses{}).Run(context.Background(), 7, json.RawMessage(`{"command":"ls"}`), ignoreOutput)

	assert.EqualError(t, err, "the sandbox could not be reached")
}
