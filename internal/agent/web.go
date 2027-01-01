package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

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

func (r *Runner) webTools(ctx context.Context, checked bool) ([]outside.Tool, error) {
	if r.gate == nil {
		return nil, nil
	}
	return r.gate.Tools(ctx, checked)
}

func (r *Runner) runWebCall(ctx context.Context, message store.Message, tool outside.Tool, call toolCall, checked bool) (result Result, asking bool, err error) {
	if call.invalid {
		return Result{Output: badArgumentsResult, Failed: true}, false, nil
	}
	reason, arguments, err := outside.SplitReason(call.Arguments)
	if err != nil {
		return Result{Output: missingReasonResult, Failed: true}, false, nil
	}
	checks, err := r.store.JobChecks(ctx, message.JobID)
	if err != nil {
		return Result{}, false, err
	}
	earlier := earlierRefusal(checks, message.ID)
	verdict := outside.Verdict{Verdict: store.VerdictUnchecked}
	if checked {
		question, err := r.question(ctx, message, tool.Name, arguments, reason, earlier)
		if err != nil {
			return Result{}, false, err
		}
		verdict = r.gate.Check(ctx, question)
		if ctx.Err() != nil {
			return Result{}, false, ctx.Err()
		}
	}
	check, err := r.store.AddCheck(ctx, store.Check{
		JobID: message.JobID, MessageID: message.ID, CallID: call.ID,
		Server: tool.Server, Tool: tool.Name, Arguments: string(arguments), Reason: reason,
		Verdict: verdict.Verdict, Note: verdict.Note,
		Pending: verdict.Verdict == store.VerdictUnchecked || verdict.Verdict == store.VerdictUnclear || (verdict.Verdict == store.VerdictRefused && earlier != nil),
	}, r.now())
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
		result, err = r.callWeb(ctx, check)
		return result, false, err
	}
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

func (r *Runner) question(ctx context.Context, message store.Message, tool string, arguments json.RawMessage, reason string, earlier *store.Check) (outside.Question, error) {
	rows, err := r.store.JobMessages(ctx, message.JobID)
	if err != nil {
		return outside.Question{}, err
	}
	question := outside.Question{Session: message.JobPublicID, Tool: tool, Arguments: arguments, StatedReason: reason}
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

func earlierRefusal(checks []store.Check, messageID int64) *store.Check {
	for _, check := range slices.Backward(checks) {
		if check.MessageID == messageID {
			continue
		}
		if check.Verdict == store.VerdictRefused && check.Answer == "" {
			return &check
		}
		return nil
	}
	return nil
}

func (r *Runner) settle(ctx context.Context, jobID int64, progress *live.Run) (stop, error) {
	rows, err := r.store.JobMessages(ctx, jobID)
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
		return stop{status: store.StatusWaiting, note: askingNote, seen: lastMessageID(rows), asking: true}, nil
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
		if result, err = r.callWeb(ctx, check); err != nil {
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
