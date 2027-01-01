package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/aaronburt/jamjar/internal/store"
)

const (
	maxToolResultCharacters = 32000

	badArgumentsResult = "The arguments for this tool call were not a JSON object."
)

type Result struct {
	Output string
	Failed bool
}

type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage
	Run         func(ctx context.Context, jobID int64, arguments json.RawMessage) (Result, error)
}

func (r *Runner) runTools(ctx context.Context, jobID int64, calls []toolCall) (failureNote string, err error) {
	for _, call := range calls {
		result, err := r.runTool(ctx, jobID, call)
		if ctx.Err() != nil {
			return "", store.ErrJobNotRunning
		}
		if err != nil {
			return fmt.Sprintf("The tool %s could not run: %s", call.Name, err), nil
		}
		output := cutInTheMiddle(result.Output)
		content, err := toolContent(call, output, result.Failed)
		if err != nil {
			return "", err
		}
		if _, err := r.store.AddToolMessage(ctx, jobID, output, content, r.now()); err != nil {
			return "", err
		}
	}
	return "", nil
}

func (r *Runner) runTool(ctx context.Context, jobID int64, call toolCall) (Result, error) {
	for _, tool := range r.tools {
		if tool.Name != call.Name {
			continue
		}
		if call.invalid {
			return Result{Output: badArgumentsResult, Failed: true}, nil
		}
		return tool.Run(ctx, jobID, call.Arguments)
	}
	return Result{Output: fmt.Sprintf("There is no tool named %s.", call.Name), Failed: true}, nil
}

func (r *Runner) storeInterruptedResults(ctx context.Context, jobID int64, rows []store.Message) error {
	stored, err := readConversation(rows)
	if err != nil {
		return err
	}
	interrupted, err := stored.interruptedCalls()
	if err != nil {
		return err
	}
	for _, call := range interrupted {
		content, err := toolContent(call, interruptedResult, true)
		if err != nil {
			return err
		}
		if _, err := r.store.AddToolMessage(ctx, jobID, interruptedResult, content, r.now()); err != nil {
			return err
		}
	}
	return nil
}

func cutInTheMiddle(output string) string {
	characters := []rune(output)
	if len(characters) <= maxToolResultCharacters {
		return output
	}
	half := maxToolResultCharacters / 2
	leftOut := withThousands(len(characters) - maxToolResultCharacters)
	return string(characters[:half]) + "\n[" + leftOut + " characters left out]\n" + string(characters[len(characters)-half:])
}

func withThousands(n int) string {
	digits := strconv.Itoa(n)
	var grouped strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return grouped.String()
}
