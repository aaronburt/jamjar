package agent

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	maxRunningJobs  = 3
	maxModelCalls   = 50
	maxOutputTokens = 8192
	sessionName     = "jamjar-job-%d"

	standingInstructions = "You are JamJar, an agent that carries out jobs for its owner on the owner's own server. Use the tools you are given to do the work, step by step, and check each result before relying on it. When the job is finished, or you need something from the owner, answer in plain text without calling a tool. Say plainly what you did and anything you could not do."

	pausedNote = "Paused after 50 model calls. Reply to continue."
	cutOffNote = "The model's reply was cut off at 8,192 tokens."
	faultNote  = "JamJar hit an unexpected fault while running this job."
)

var retryWaits = []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second}

type Store interface {
	RequeueRunningJobs(ctx context.Context, at time.Time) (int64, error)
	ClaimQueuedJob(ctx context.Context, at time.Time) (store.Job, bool, error)
	JobMessages(ctx context.Context, jobID int64) ([]store.Message, error)
	AddAgentMessage(ctx context.Context, jobID int64, text, content string, inputTokens, outputTokens int, at time.Time) (store.Message, error)
	AddToolMessage(ctx context.Context, jobID int64, text, content string, at time.Time) (store.Message, error)
	EndRun(ctx context.Context, jobID int64, status, note string, seenMessageID int64, at time.Time) (store.RunOutcome, error)
}

type Model interface {
	Stream(ctx context.Context, request llm.Request) iter.Seq2[llm.Piece, error]
}

type Config struct {
	Store  Store
	Model  Model
	Tools  []Tool
	Live   *live.Hub
	Logger *slog.Logger
	Now    func() time.Time
	Wait   func(ctx context.Context, wait time.Duration) error
}

type Runner struct {
	store  Store
	model  Model
	tools  []Tool
	live   *live.Hub
	logger *slog.Logger
	now    func() time.Time
	wait   func(ctx context.Context, wait time.Duration) error
	wake   chan struct{}

	mu      sync.Mutex
	cancels map[int64]*context.CancelFunc
}

func New(config Config) *Runner {
	wait := config.Wait
	if wait == nil {
		wait = waitOnTheClock
	}
	return &Runner{
		store:   config.Store,
		model:   config.Model,
		tools:   config.Tools,
		live:    config.Live,
		logger:  config.Logger,
		now:     config.Now,
		wait:    wait,
		wake:    make(chan struct{}, 1),
		cancels: map[int64]*context.CancelFunc{},
	}
}

func (r *Runner) Wake() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Runner) Cancel(jobID int64) {
	r.mu.Lock()
	cancel := r.cancels[jobID]
	r.mu.Unlock()
	if cancel != nil {
		(*cancel)()
	}
}

func (r *Runner) Run(ctx context.Context) error {
	requeued, err := r.store.RequeueRunningJobs(ctx, r.now())
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return err
	}
	if requeued > 0 {
		r.logger.Info("jobs interrupted by a restart were queued again", "jobs", requeued)
	}

	var jobs sync.WaitGroup
	defer jobs.Wait()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	finished := make(chan struct{}, maxRunningJobs)
	running := 0
	for {
		for running < maxRunningJobs && ctx.Err() == nil {
			job, claimed, err := r.store.ClaimQueuedJob(ctx, r.now())
			if err != nil {
				if ctx.Err() != nil {
					break
				}
				return err
			}
			if !claimed {
				break
			}
			running++
			r.live.JobChanged(ctx, job.ID)
			jobContext, cancel := context.WithCancel(ctx)
			r.mu.Lock()
			r.cancels[job.ID] = &cancel
			r.mu.Unlock()
			jobs.Go(func() {
				defer func() {
					r.mu.Lock()
					if r.cancels[job.ID] == &cancel {
						delete(r.cancels, job.ID)
					}
					r.mu.Unlock()
					cancel()
					finished <- struct{}{}
				}()
				r.runGuarded(jobContext, job)
			})
		}
		select {
		case <-ctx.Done():
			return nil
		case <-r.wake:
		case <-finished:
			running--
		}
	}
}

func (r *Runner) endRun(ctx context.Context, jobID int64, status, note string, seenMessageID int64) (store.RunOutcome, error) {
	outcome, err := r.store.EndRun(ctx, jobID, status, note, seenMessageID, r.now())
	if err == nil && outcome == store.RunEnded {
		r.live.JobChanged(ctx, jobID)
	}
	return outcome, err
}

func (r *Runner) runGuarded(ctx context.Context, job store.Job) {
	progress := r.live.Follow(job.ID)
	defer progress.End()
	defer func() {
		fault := recover()
		if fault == nil {
			return
		}
		r.logger.Error("job run hit an unexpected fault", "job", job.ID, "fault", fmt.Sprint(fault), "stack", string(debug.Stack()))
		if _, err := r.endRun(context.WithoutCancel(ctx), job.ID, store.StatusFailed, faultNote, maxMessageID); err != nil {
			r.logger.Error("job could not be marked failed", "job", job.ID, "error", err)
		}
	}()
	if err := r.runJob(ctx, job, progress); err != nil && ctx.Err() == nil {
		r.logger.Error("job run stopped on an error", "job", job.ID, "error", err)
		if _, err := r.endRun(ctx, job.ID, store.StatusFailed, faultNote, maxMessageID); err != nil {
			r.logger.Error("job could not be marked failed", "job", job.ID, "error", err)
		}
	}
}

func (r *Runner) runJob(ctx context.Context, job store.Job, progress *live.Run) error {
	rows, err := r.store.JobMessages(ctx, job.ID)
	if err != nil {
		return err
	}
	if err := r.storeInterruptedResults(ctx, job.ID, rows); err != nil {
		return ignoreNotRunning(err)
	}

	calls := 0
	for {
		rows, err := r.store.JobMessages(ctx, job.ID)
		if err != nil {
			return err
		}
		conversation, err := toConversation(rows)
		if err != nil {
			return err
		}
		seen := rows[len(rows)-1].ID

		status, note := "", ""
		var reply *llm.End
		var text string
		if calls >= maxModelCalls {
			status, note = store.StatusWaiting, pausedNote
		} else {
			text, reply, err = r.ask(ctx, job, conversation, progress)
			calls++
			switch {
			case ctx.Err() != nil:
				return nil
			case err != nil:
				status, note = store.StatusFailed, failureNote(err)
			case reply.CutOff:
				status, note = store.StatusFailed, cutOffNote
			}
		}

		if status == "" {
			asked := parseToolCalls(reply.ToolCalls)
			content, err := agentContent(text, reply.Thinking, asked)
			if err != nil {
				return err
			}
			message, err := r.store.AddAgentMessage(ctx, job.ID, text, content, reply.InputTokens, reply.OutputTokens, r.now())
			if err != nil {
				return ignoreNotRunning(err)
			}
			r.live.MessageSaved(message)
			if len(asked) == 0 {
				status = store.StatusDone
			} else if note, err = r.runTools(ctx, job.ID, asked, progress); err != nil {
				return ignoreNotRunning(err)
			} else if note != "" {
				status = store.StatusFailed
			} else {
				continue
			}
		}

		if ctx.Err() != nil {
			return nil
		}
		outcome, err := r.endRun(ctx, job.ID, status, note, seen)
		if err != nil {
			return err
		}
		if outcome != store.OwnerSpoke {
			return nil
		}
		calls = 0
	}
}

func (r *Runner) ask(ctx context.Context, job store.Job, conversation []llm.Message, progress *live.Run) (string, *llm.End, error) {
	request := llm.Request{
		Model:           job.Model,
		Session:         fmt.Sprintf(sessionName, job.ID),
		System:          standingInstructions,
		Messages:        conversation,
		MaxOutputTokens: maxOutputTokens,
	}
	for _, tool := range r.tools {
		request.Tools = append(request.Tools, llm.Tool{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters})
	}
	for attempt := 0; ; attempt++ {
		text, end, err := r.askOnce(ctx, request, progress)
		if err == nil {
			return text, end, nil
		}
		var failure *llm.Error
		if ctx.Err() != nil || attempt >= len(retryWaits) || !errors.As(err, &failure) || !failure.Retryable {
			return "", nil, err
		}
		r.logger.Warn("model call failed and will be retried", "job", job.ID, "attempt", attempt+1, "error", err)
		if err := r.wait(ctx, retryWaits[attempt]); err != nil {
			return "", nil, err
		}
	}
}

func (r *Runner) askOnce(ctx context.Context, request llm.Request, progress *live.Run) (string, *llm.End, error) {
	progress.Begin(live.SourceReply)
	var text strings.Builder
	var end *llm.End
	for piece, err := range r.model.Stream(ctx, request) {
		if err != nil {
			return "", nil, err
		}
		text.WriteString(piece.Text)
		progress.Write(piece.Text)
		if piece.End != nil {
			end = piece.End
		}
	}
	if end == nil {
		return "", nil, errors.New("the model's reply ended without its closing piece")
	}
	return text.String(), end, nil
}

func failureNote(err error) string {
	var failure *llm.Error
	if errors.As(err, &failure) {
		return failure.Message
	}
	return err.Error()
}

func ignoreNotRunning(err error) error {
	if errors.Is(err, store.ErrJobNotRunning) {
		return nil
	}
	return err
}

func waitOnTheClock(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
