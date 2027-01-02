package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/sandbox"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	commandsOffResult    = "Commands are switched off for this chat."
	missingCommandResult = "This tool needs the argument command, holding the command to run as text."
	noOutput             = "(no output)"
	furtherSites         = " When a command needs another website, call " + outside.SiteTool + " first."
	outputCutLine        = "[output past 1 MB left out]"
	commandDescription   = "Run a shell command in this job's own folder inside the sandbox, a Linux machine with %s. Returns what the command printed and its exit code."
)

var internetWords = map[string]string{
	internet.Offline: "no internet",
	internet.Limited: "no internet apart from PyPI and npm, so that pip and npm can install packages.%s Programs go online through the proxy named in HTTPS_PROXY",
	internet.Full:    "access to public websites. Programs go online through the proxy named in HTTPS_PROXY",
}

type CommandRunner interface {
	Run(ctx context.Context, command sandbox.Command, output func(text string)) (sandbox.Result, error)
}

type Passes interface {
	Pass(ctx context.Context, jobID int64, lasts time.Duration) (string, error)
}

func commandWords(level string, opensSites bool) string {
	words := cmp.Or(internetWords[level], internetWords[internet.Offline])
	if level == internet.Limited {
		further := ""
		if opensSites {
			further = furtherSites
		}
		words = fmt.Sprintf(words, further)
	}
	return fmt.Sprintf(commandDescription, words)
}

func CommandTool(runner CommandRunner, settings store.Settings, passes Passes) Tool {
	return Tool{
		Name:        outside.CommandTool,
		Description: commandWords(internet.Offline, false),
		Describe:    commandWords,
		Parameters:  json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"},"description":{"type":"string","description":"What this command is for, in plain words and under 80 characters, such as \"List the photos by year\". The owner sees it as this step's line."}},"required":["command","description"]}`),
		Run: func(ctx context.Context, jobID int64, arguments json.RawMessage, output func(text string)) (Result, error) {
			command, _ := commandIn(arguments)
			if command == "" {
				return Result{Output: missingCommandResult, Failed: true}, nil
			}
			seconds, err := CommandSeconds.In(ctx, settings)
			if err != nil {
				return Result{}, err
			}
			pass, err := passes.Pass(ctx, jobID, time.Duration(seconds)*time.Second)
			if err != nil {
				return Result{}, err
			}
			ran, err := runner.Run(ctx, sandbox.Command{JobID: jobID, Command: command, Seconds: seconds, Pass: pass}, output)
			if err != nil {
				return Result{}, err
			}
			return describe(ran, seconds), nil
		},
	}
}

func commandIn(arguments json.RawMessage) (command, description string) {
	var input struct {
		Command     string `json:"command"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(arguments, &input); err != nil || strings.TrimSpace(input.Command) == "" {
		return "", ""
	}
	return input.Command, input.Description
}

func describe(ran sandbox.Result, seconds int) Result {
	output := ran.Output
	if output == "" {
		output = noOutput
	}
	var notes []string
	if ran.OutputCut {
		notes = append(notes, outputCutLine)
	}
	if ran.TimedOut {
		notes = append(notes, fmt.Sprintf("timed out after %d seconds", seconds))
	}
	if ran.ExitCode != 0 {
		notes = append(notes, fmt.Sprintf("exit code %d", ran.ExitCode))
	}
	if len(notes) > 0 {
		output = strings.TrimSuffix(output, "\n") + "\n" + strings.Join(notes, "\n")
	}
	return Result{Output: output, Failed: ran.TimedOut || ran.ExitCode != 0}
}
