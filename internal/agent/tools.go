package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

const badArgumentsResult = "The arguments for this tool call were not a JSON object."

type Result struct {
	Output string
	Failed bool

	asked   bool
	skipped bool
}

type Tool struct {
	Name        string
	Description string
	Describe    func(internetLevel string, opensSites bool) string
	Parameters  json.RawMessage
	Run         func(ctx context.Context, jobID int64, arguments json.RawMessage, output func(text string)) (Result, error)
}

func (r *Runner) runTools(ctx context.Context, message store.Message, calls []toolCall, seen int64, progress *live.Run) (stop, error) {
	for index, call := range calls {
		ownerSpoke, err := r.store.OwnerSpokeSince(ctx, message.JobID, seen)
		if err != nil {
			return stop{}, err
		}
		if ownerSpoke {
			return stop{}, r.saveResults(ctx, message.JobID, calls[index:], notRun(skippedResult))
		}
		progress.Begin(live.SourceCommand)
		result, asking, err := r.runCall(ctx, message, call, progress.Write)
		if ctx.Err() != nil {
			return stop{}, store.ErrJobNotRunning
		}
		if err != nil {
			return stop{status: store.StatusFailed, note: fmt.Sprintf("The tool %s could not run: %s", call.Name, err)}, nil
		}
		if asking {
			return stop{status: store.StatusWaiting, note: askingNoteFor(call.Name), asking: true}, nil
		}
		if err := r.saveResult(ctx, message.JobID, call, result); err != nil {
			return stop{}, err
		}
		if result.asked {
			return stop{status: store.StatusWaiting}, r.saveResults(ctx, message.JobID, calls[index+1:], notRun(waitingResult))
		}
	}
	return stop{}, nil
}

func notRun(why string) Result {
	return Result{Output: why, Failed: true, skipped: true}
}

func (r *Runner) saveResult(ctx context.Context, jobID int64, call toolCall, result Result) error {
	most, err := r.store.Limit(ctx, StepOutput)
	if err != nil {
		return err
	}
	output := cutInTheMiddle(result.Output, most)
	content, err := toolContent(call, output, result)
	if err != nil {
		return err
	}
	return r.saveToolMessage(ctx, jobID, output, content)
}

func (r *Runner) saveToolMessage(ctx context.Context, jobID int64, output, content string) error {
	message, err := r.store.AddToolMessage(ctx, jobID, output, content, r.now())
	if err != nil {
		return err
	}
	r.live.MessageSaved(message)
	return nil
}

func (r *Runner) runCall(ctx context.Context, message store.Message, call toolCall, output func(text string)) (result Result, asking bool, err error) {
	job, err := r.findJob(ctx, message.JobID)
	if err != nil {
		return Result{}, false, err
	}
	for _, tool := range r.tools {
		if tool.Name != call.Name {
			continue
		}
		if tool.Name == outside.CommandTool {
			return r.runCommand(ctx, message, job, tool, call, output)
		}
		if tool.Name == outside.SiteTool {
			return r.openSite(ctx, message, job, tool, call)
		}
		if tool.Name == SuggestNote && !job.Memory {
			return Result{Output: memoryOffResult, Failed: true}, false, nil
		}
		if call.invalid {
			return Result{Output: badArgumentsResult, Failed: true}, false, nil
		}
		result, err = tool.Run(ctx, message.JobID, call.Arguments, output)
		return result, false, err
	}
	webTools, err := r.webTools(ctx, job)
	if err != nil {
		return Result{}, false, err
	}
	for _, tool := range webTools {
		if tool.Name == call.Name {
			return r.runWebCall(ctx, message, tool, call, job)
		}
	}
	return Result{Output: fmt.Sprintf("There is no tool named %s.", call.Name), Failed: true}, false, nil
}

func cutInTheMiddle(output string, most int) string {
	characters := []rune(output)
	if len(characters) <= most {
		return output
	}
	half := most / 2
	leftOut := withThousands(int64(len(characters) - most))
	return string(characters[:half]) + "\n[" + leftOut + " characters left out]\n" + string(characters[len(characters)-half:])
}

func withThousands(n int64) string {
	digits := strconv.FormatInt(n, 10)
	var grouped strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return grouped.String()
}
