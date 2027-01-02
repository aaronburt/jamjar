package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	missingReasonResult = "This tool needs the argument reason, saying why the owner's request needs this call."
	refusedResult       = "This call was not allowed. %s"
	deniedResult        = "The owner did not allow this call. Carry on without it."
	skippedResult       = "This call was not run, because the owner wrote a message first."
	waitingResult       = "This call was not run, because the owner was asked a question first."
	webOffResult        = "Web access is switched off."
)

func askingNoteFor(tool string) string {
	switch tool {
	case outside.CommandTool:
		return askingCommandNote
	case outside.SiteTool:
		return askingSiteNote
	default:
		return askingWebNote
	}
}

func (r *Runner) webOn(ctx context.Context, job store.Job) (bool, error) {
	if !job.Web || r.gate == nil {
		return job.Web, nil
	}
	return r.gate.Open(ctx, false)
}

func (r *Runner) webTools(ctx context.Context, job store.Job) ([]outside.Tool, error) {
	if r.gate == nil || !job.Web {
		return nil, nil
	}
	return r.gate.Tools(ctx, job.SafetyCheck)
}

func (r *Runner) runWebCall(ctx context.Context, message store.Message, tool outside.Tool, call toolCall, job store.Job) (result Result, asking bool, err error) {
	if call.invalid {
		return Result{Output: badArgumentsResult, Failed: true}, false, nil
	}
	reason, arguments, err := outside.SplitReason(call.Arguments)
	if err != nil {
		return Result{Output: missingReasonResult, Failed: true}, false, nil
	}
	return r.checked(ctx, message, job, store.Check{
		CallID: call.ID, Server: tool.Server, Tool: tool.Name, Arguments: string(arguments), Reason: reason,
	}, func(check store.Check) (Result, error) { return r.callWeb(ctx, check) })
}

func (r *Runner) runCommand(ctx context.Context, message store.Message, job store.Job, tool Tool, call toolCall, output func(text string)) (result Result, asking bool, err error) {
	if !job.Commands {
		return Result{Output: commandsOffResult, Failed: true}, false, nil
	}
	if call.invalid {
		return Result{Output: badArgumentsResult, Failed: true}, false, nil
	}
	judged := job.SafetyCheck && r.gate != nil
	if judged && job.Internet != internet.Full {
		if judged, err = r.gate.ChecksCommands(ctx); err != nil {
			return Result{}, false, err
		}
	}
	command, reason := commandIn(call.Arguments)
	if !judged || command == "" {
		result, err = tool.Run(ctx, message.JobID, call.Arguments, output)
		return result, false, err
	}
	arguments, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		return Result{}, false, err
	}
	return r.checked(ctx, message, job, store.Check{
		CallID: call.ID, Server: outside.ServerSandbox, Tool: tool.Name, Arguments: string(arguments), Reason: reason,
	}, func(check store.Check) (Result, error) { return r.runCheckedCommand(ctx, check, output) })
}

func (r *Runner) checked(ctx context.Context, message store.Message, job store.Job, call store.Check, run func(check store.Check) (Result, error)) (result Result, asking bool, err error) {
	checks, err := r.store.JobChecks(ctx, job.ID)
	if err != nil {
		return Result{}, false, err
	}
	askAfter, err := r.store.Limit(ctx, AskAfter)
	if err != nil {
		return Result{}, false, err
	}
	earlier, refusals := earlierRefusals(checks, message.ID)
	verdict := outside.Verdict{Verdict: store.VerdictUnchecked}
	if job.SafetyCheck {
		question, err := r.question(ctx, job, call, earlier)
		if err != nil {
			return Result{}, false, err
		}
		verdict = r.gate.Check(ctx, question)
		if ctx.Err() != nil {
			return Result{}, false, ctx.Err()
		}
	}
	call.JobID, call.MessageID, call.Verdict, call.Note = job.ID, message.ID, verdict.Verdict, verdict.Note
	call.Pending = verdict.Verdict == store.VerdictUnchecked || verdict.Verdict == store.VerdictUnclear || (verdict.Verdict == store.VerdictRefused && refusals+1 >= askAfter)
	check, err := r.store.AddCheck(ctx, call, r.now())
	if err != nil {
		return Result{}, false, err
	}
	r.live.CheckSaved(check)
	switch {
	case check.Pending:
		return Result{}, true, nil
	case check.Verdict == store.VerdictRefused:
		return Result{Output: fmt.Sprintf(refusedResult, check.Note), Failed: true}, false, nil
	default:
		result, err = run(check)
		return result, false, err
	}
}

func (r *Runner) runAnswered(ctx context.Context, check store.Check, output func(text string)) (Result, error) {
	job, err := r.findJob(ctx, check.JobID)
	if err != nil {
		return Result{}, err
	}
	webOn, err := r.webOn(ctx, job)
	if err != nil {
		return Result{}, err
	}
	switch {
	case check.Server == outside.ServerSandbox && !job.Commands:
		return Result{Output: commandsOffResult, Failed: true}, nil
	case check.Tool == outside.SiteTool && !webOn:
		return Result{Output: webOffResult, Failed: true}, nil
	case check.Server == outside.ServerSandbox:
		return r.runCheckedCommand(ctx, check, output)
	case !job.Web:
		return Result{Output: webOffResult, Failed: true}, nil
	default:
		return r.callWeb(ctx, check)
	}
}

func (r *Runner) runCheckedCommand(ctx context.Context, check store.Check, output func(text string)) (Result, error) {
	index := slices.IndexFunc(r.tools, func(tool Tool) bool { return tool.Name == check.Tool })
	if index < 0 {
		return Result{}, fmt.Errorf("there is no tool named %s", check.Tool)
	}
	if err := r.store.StartCheck(ctx, check.ID); err != nil {
		return Result{}, err
	}
	return r.tools[index].Run(ctx, check.JobID, json.RawMessage(check.Arguments), output)
}

func (r *Runner) callWeb(ctx context.Context, check store.Check) (Result, error) {
	open, err := r.gate.Open(ctx, check.Verdict != store.VerdictUnchecked)
	if err != nil {
		return Result{}, err
	}
	if !open {
		return Result{Output: webOffResult, Failed: true}, nil
	}
	if err := r.store.StartCheck(ctx, check.ID); err != nil {
		return Result{}, err
	}
	output, failed := r.gate.Call(ctx, check.Tool, json.RawMessage(check.Arguments))
	return Result{Output: output, Failed: failed}, nil
}

func (r *Runner) question(ctx context.Context, job store.Job, call store.Check, earlier *store.Check) (outside.Question, error) {
	rows, err := r.messages(ctx, job.ID)
	if err != nil {
		return outside.Question{}, err
	}
	question := outside.Question{Session: job.PublicID, Tool: call.Tool, Arguments: json.RawMessage(call.Arguments), StatedReason: call.Reason, AnyTopic: !job.Commands}
	for _, row := range rows {
		if row.Role == store.RoleOwner && row.Text != "" {
			question.OwnerMessages = append(question.OwnerMessages, row.Text)
		}
	}
	if earlier != nil {
		question.EarlierRefusal = &outside.Refusal{Tool: earlier.Tool, Arguments: json.RawMessage(earlier.Arguments), Guidance: earlier.Note}
	}
	return question, nil
}

func earlierRefusals(checks []store.Check, messageID int64) (last *store.Check, inARow int) {
	counted := messageID
	for _, check := range slices.Backward(checks) {
		if check.MessageID == messageID {
			continue
		}
		if check.Verdict != store.VerdictRefused || check.Answer != "" {
			break
		}
		if last == nil {
			last = &check
		}
		if check.MessageID != counted {
			counted = check.MessageID
			inARow++
		}
	}
	return last, inARow
}

func (r *Runner) settle(ctx context.Context, jobID int64, progress *live.Run) (stop, error) {
	rows, err := r.messages(ctx, jobID)
	if err != nil {
		return stop{}, err
	}
	stored, err := readConversation(rows)
	if err != nil {
		return stop{}, err
	}
	message, unfinished, ownerSpoke, err := stored.unfinishedCalls()
	if err != nil || len(unfinished) == 0 {
		return stop{}, err
	}
	checks, err := r.store.JobChecks(ctx, jobID)
	if err != nil {
		return stop{}, err
	}
	first := unfinished[0]
	if !ownerSpoke && slices.ContainsFunc(checks, func(check store.Check) bool {
		return check.MessageID == message.ID && check.CallID == first.ID && check.Pending
	}) {
		return stop{status: store.StatusWaiting, note: askingNoteFor(first.Name), seen: lastMessageID(rows), asking: true}, nil
	}
	index := slices.IndexFunc(checks, func(check store.Check) bool {
		return check.MessageID == message.ID && check.CallID == first.ID && check.Answer != "" && !check.Started
	})
	if index < 0 {
		if ownerSpoke {
			if err := r.saveResult(ctx, jobID, first, Result{Output: unfinishedResult, Failed: true}); err != nil {
				return stop{}, err
			}
			return stop{}, r.saveResults(ctx, jobID, unfinished[1:], notRun(skippedResult))
		}
		return stop{}, r.saveResults(ctx, jobID, unfinished, Result{Output: interruptedResult, Failed: true})
	}

	check := checks[index]
	r.live.CheckSaved(check)
	result := Result{Output: deniedResult, Failed: true}
	if check.Answer == store.AnswerAllowed {
		progress.Begin(live.SourceCommand)
		if result, err = r.runAnswered(ctx, check, progress.Write); err != nil {
			return stop{}, err
		}
		if ctx.Err() != nil {
			return stop{}, store.ErrJobNotRunning
		}
	}
	if err := r.saveResult(ctx, jobID, first, result); err != nil {
		return stop{}, err
	}
	if ownerSpoke {
		return stop{}, r.saveResults(ctx, jobID, unfinished[1:], notRun(skippedResult))
	}
	stopped, err := r.runTools(ctx, message, unfinished[1:], lastMessageID(rows), progress)
	stopped.seen = lastMessageID(rows)
	return stopped, err
}

func (r *Runner) saveResults(ctx context.Context, jobID int64, calls []toolCall, result Result) error {
	for _, call := range calls {
		if err := r.saveResult(ctx, jobID, call, result); err != nil {
			return err
		}
	}
	return nil
}
