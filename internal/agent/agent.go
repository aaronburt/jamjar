package agent

import (
	"cmp"
	"context"
	"encoding/json"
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
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	MaxInstructions     = 4000
	InstructionsSetting = "instructions"

	StandingInstructions = "You are " + defaultAgentName + ", an agent that carries out jobs for its owner on the owner's own server. Use the tools you are given to do the work, step by step, and check each result before relying on it. When the job is finished, answer without calling a tool. Your answers are shown with Markdown formatting. When you cannot go on without something from the owner, call ask_owner with your question. Say plainly what you did and anything you could not do."

	pausedNote        = "Paused after %d model calls. Reply to continue."
	cutOffNote        = "The model's reply was cut off at %s tokens."
	fileNote          = "%s could not be added to this chat: %s"
	faultNote         = "JamJar hit an unexpected fault while running this chat."
	askingWebNote     = "Waiting for you to allow or deny a web call."
	askingCommandNote = "Waiting for you to allow or deny a command."
	askingSiteNote    = "Waiting for you to allow or deny a website."

	agentNameInstruction   = " Your name is %s."
	ownerNameInstruction   = " The owner's name is %s."
	chartInstruction       = ` To show a chart, write a code block in the language chart that holds only JSON, such as {"type":"bar","title":"Running cost a year","unit":"£","labels":["Bosch","Beko"],"series":[{"name":"Cost","values":[57,71]}]}. The type is bar to compare, line for change over time, or pie for up to 5 parts of a whole. A bar or line chart takes up to 5 series, each with one value for every label.`
	visualInstruction      = " The owner prefers visual answers. When numbers can be compared or change over time, show a chart, and use a table for other comparisons. Keep the words around them short. Never make up numbers to fill a chart."
	textInstruction        = " The owner prefers answers in words. Show a chart only when the owner asks for one, and use a table only when words would be hard to follow."
	webOffInstruction      = " Web access is switched off for this chat, so you cannot search the web or open pages."
	commandsOffInstruction = " Commands are switched off for this chat, so you cannot run code, or make or read files."
	memoryOffInstruction   = " " + memoryOffResult
	switchedOffInstruction = " Only the owner can switch it back on. If the work needs it, say so and do what you can without it."
)

var retryWaits = []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second}

type Store interface {
	RequeueRunningJobs(ctx context.Context, at time.Time) (int64, error)
	ClaimQueuedJob(ctx context.Context, at time.Time) (store.Job, bool, error)
	FindJob(ctx context.Context, id int64) (store.Job, bool, error)
	JobMessages(ctx context.Context, jobID int64) ([]store.Message, error)
	AddAgentMessage(ctx context.Context, jobID int64, text, content string, inputTokens, outputTokens int, at time.Time) (store.Message, error)
	AddToolMessage(ctx context.Context, jobID int64, text, content string, at time.Time) (store.Message, error)
	EndRun(ctx context.Context, jobID int64, status, note string, seenMessageID int64, at time.Time) (store.RunOutcome, error)
	AddCheck(ctx context.Context, check store.Check, at time.Time) (store.Check, error)
	JobChecks(ctx context.Context, jobID int64) ([]store.Check, error)
	StartCheck(ctx context.Context, id int64) error
	DenyPendingChecks(ctx context.Context, jobID int64) error
	OwnerSpokeSince(ctx context.Context, jobID, messageID int64) (bool, error)
	Setting(ctx context.Context, key string) (value string, set bool, err error)
	Limit(ctx context.Context, limit store.Limit) (int, error)
	Memory(ctx context.Context) (store.Memory, error)
}

type Model interface {
	Stream(ctx context.Context, request llm.Request) iter.Seq2[llm.Piece, error]
}

type Outside interface {
	Open(ctx context.Context, checked bool) (bool, error)
	Tools(ctx context.Context, checked bool) ([]outside.Tool, error)
	Check(ctx context.Context, question outside.Question) outside.Verdict
	Call(ctx context.Context, tool string, arguments json.RawMessage) (output string, failed bool)
	ChecksCommands(ctx context.Context) (bool, error)
}

type Files interface {
	Deliver(ctx context.Context, jobID int64, file store.File) error
}

type Config struct {
	Store   Store
	Model   Model
	Tools   []Tool
	Outside Outside
	Files   Files
	OwnSite string
	Live    *live.Hub
	Logger  *slog.Logger
	Now     func() time.Time
	Wait    func(ctx context.Context, wait time.Duration) error
}

type Runner struct {
	store   Store
	model   Model
	tools   []Tool
	gate    Outside
	files   Files
	ownSite string
	live    *live.Hub
	logger  *slog.Logger
	now     func() time.Time
	wait    func(ctx context.Context, wait time.Duration) error
	wake    chan struct{}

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
		gate:    config.Outside,
		files:   config.Files,
		ownSite: config.OwnSite,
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
	finished := make(chan struct{}, JobsAtOnce.Most)
	running := 0
	for {
		atOnce, err := r.store.Limit(ctx, JobsAtOnce)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		for running < atOnce && ctx.Err() == nil {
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
	progress := r.live.Follow(job)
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
	stopped, err := r.settle(ctx, job.ID, progress)
	if err != nil {
		return ignoreNotRunning(err)
	}

	calls := 0
	for {
		if ctx.Err() != nil {
			return nil
		}
		if stopped.status == "" {
			var pauseAfter int
			if pauseAfter, err = r.store.Limit(ctx, PauseAfter); err != nil {
				return err
			}
			if calls >= pauseAfter {
				stopped, err = r.pause(ctx, job.ID, calls)
			} else {
				stopped, err = r.step(ctx, job.ID, progress)
				calls++
			}
			if ctx.Err() != nil {
				return nil
			}
			if err != nil {
				return ignoreNotRunning(err)
			}
			if stopped.status == "" {
				continue
			}
		}

		outcome, err := r.endRun(ctx, job.ID, stopped.status, stopped.note, stopped.seen)
		if err != nil {
			return err
		}
		if outcome != store.OwnerSpoke {
			return nil
		}
		if stopped.asking {
			if err := r.store.DenyPendingChecks(ctx, job.ID); err != nil {
				return err
			}
		}
		if stopped, err = r.settle(ctx, job.ID, progress); err != nil {
			return ignoreNotRunning(err)
		}
		calls = 0
	}
}

type stop struct {
	status string
	note   string
	seen   int64
	asking bool
}

func (r *Runner) pause(ctx context.Context, jobID int64, calls int) (stop, error) {
	rows, err := r.messages(ctx, jobID)
	if err != nil {
		return stop{}, err
	}
	return stop{status: store.StatusWaiting, note: fmt.Sprintf(pausedNote, calls), seen: lastMessageID(rows)}, nil
}

func (r *Runner) deliverFiles(ctx context.Context, jobID int64) (note string, err error) {
	rows, err := r.messages(ctx, jobID)
	if err != nil {
		return "", err
	}
	delivered := map[int64]bool{}
	for _, row := range rows {
		for _, file := range row.Files {
			if file.Delivered {
				continue
			}
			if err := r.files.Deliver(ctx, jobID, file); err != nil {
				r.logger.Error("an added file could not be delivered", "job", jobID, "file", file.ID, "error", err)
				note = fmt.Sprintf(fileNote, file.Name, err)
				break
			}
			delivered[row.ID] = true
		}
		if note != "" {
			break
		}
	}
	if len(delivered) == 0 {
		return note, nil
	}
	if rows, err = r.messages(ctx, jobID); err != nil {
		return "", err
	}
	for _, row := range rows {
		if delivered[row.ID] {
			r.live.MessageSaved(row)
		}
	}
	return note, nil
}

func (r *Runner) findJob(ctx context.Context, jobID int64) (store.Job, error) {
	job, found, err := r.store.FindJob(ctx, jobID)
	if err != nil {
		return store.Job{}, err
	}
	if !found {
		return store.Job{}, store.ErrJobNotRunning
	}
	return job, nil
}

func (r *Runner) step(ctx context.Context, jobID int64, progress *live.Run) (stop, error) {
	job, err := r.findJob(ctx, jobID)
	if err != nil {
		return stop{}, err
	}
	var note string
	if job.Commands {
		if note, err = r.deliverFiles(ctx, jobID); err != nil {
			return stop{}, err
		}
	}
	rows, err := r.messages(ctx, job.ID)
	if err != nil {
		return stop{}, err
	}
	if note != "" {
		return stop{status: store.StatusFailed, note: note, seen: lastMessageID(rows)}, nil
	}
	conversation, err := toConversation(rows)
	if err != nil {
		return stop{}, err
	}
	seen := lastMessageID(rows)

	longest, err := r.store.Limit(ctx, ReplyLength)
	if err != nil {
		return stop{}, err
	}
	text, reply, err := r.ask(ctx, job, conversation, longest, progress)
	switch {
	case ctx.Err() != nil:
		return stop{}, nil
	case err != nil:
		return stop{status: store.StatusFailed, note: failureNote(err), seen: seen}, nil
	case reply.CutOff:
		return stop{status: store.StatusFailed, note: fmt.Sprintf(cutOffNote, withThousands(int64(longest))), seen: seen}, nil
	}

	asked := parseToolCalls(reply.ToolCalls)
	content, err := agentContent(text, reply.Thinking, asked)
	if err != nil {
		return stop{}, err
	}
	message, err := r.store.AddAgentMessage(ctx, job.ID, withQuestions(text, asked), content, reply.InputTokens, reply.OutputTokens, r.now())
	if err != nil {
		return stop{}, err
	}
	r.live.MessageSaved(message)
	if len(asked) == 0 {
		return stop{status: store.StatusDone, seen: seen}, nil
	}
	stopped, err := r.runTools(ctx, message, asked, seen, progress)
	stopped.seen = seen
	return stopped, err
}

func (r *Runner) messages(ctx context.Context, jobID int64) ([]store.Message, error) {
	rows, err := r.store.JobMessages(ctx, jobID)
	if err == nil && len(rows) == 0 {
		return nil, store.ErrJobNotRunning
	}
	return rows, err
}

func lastMessageID(rows []store.Message) int64 {
	return rows[len(rows)-1].ID
}

func (r *Runner) ask(ctx context.Context, job store.Job, conversation []llm.Message, longest int, progress *live.Run) (string, *llm.End, error) {
	instructions, err := r.instructions(ctx, job)
	if err != nil {
		return "", nil, err
	}
	patience, err := store.ReplyWait.Seconds(ctx, r.store)
	if err != nil {
		return "", nil, err
	}
	retries, err := r.store.Limit(ctx, Retries)
	if err != nil {
		return "", nil, err
	}
	request := llm.Request{
		Model:           job.Model,
		Thinking:        job.Thinking,
		Session:         job.PublicID,
		System:          instructions,
		Messages:        conversation,
		MaxOutputTokens: longest,
		Patience:        patience,
	}
	sites, err := r.opensSites(ctx, job)
	if err != nil {
		return "", nil, err
	}
	for _, tool := range r.tools {
		switch tool.Name {
		case outside.CommandTool:
			if !job.Commands {
				continue
			}
		case outside.SiteTool:
			if !sites {
				continue
			}
		case SuggestNote:
			if !job.Memory {
				continue
			}
		}
		if tool.Describe != nil {
			tool.Description = tool.Describe(job.Internet, sites)
		}
		request.Tools = append(request.Tools, llm.Tool{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters})
	}
	webTools, err := r.webTools(ctx, job)
	if err != nil {
		return "", nil, err
	}
	for _, tool := range webTools {
		request.Tools = append(request.Tools, llm.Tool{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters})
	}
	for attempt := 0; ; attempt++ {
		text, end, err := r.askOnce(ctx, request, progress)
		if err == nil {
			return text, end, nil
		}
		var failure *llm.Error
		if ctx.Err() != nil || attempt >= retries || !errors.As(err, &failure) || !failure.Retryable {
			return "", nil, err
		}
		r.logger.Warn("model call failed and will be retried", "job", job.ID, "attempt", attempt+1, "error", err)
		if err := r.wait(ctx, retryWaits[min(attempt, len(retryWaits)-1)]); err != nil {
			return "", nil, err
		}
	}
}

func (r *Runner) instructions(ctx context.Context, job store.Job) (string, error) {
	webOn, err := r.webOn(ctx, job)
	if err != nil {
		return "", err
	}
	instructions, starting, err := Instructions(ctx, r.store)
	if err != nil {
		return "", err
	}
	if instructions != starting {
		called, _, err := r.store.Setting(ctx, AgentNameSetting)
		if err != nil {
			return "", err
		}
		instructions += fmt.Sprintf(agentNameInstruction, cmp.Or(called, defaultAgentName))
	}
	name, _, err := r.store.Setting(ctx, OwnerNameSetting)
	if err != nil {
		return "", err
	}
	if name != "" {
		instructions += fmt.Sprintf(ownerNameInstruction, name)
	}
	style, _, err := r.store.Setting(ctx, ReplyStyleSetting)
	if err != nil {
		return "", err
	}
	instructions += chartInstruction
	if style == RepliesText {
		instructions += textInstruction
	} else {
		instructions += visualInstruction
	}
	if !webOn {
		instructions += webOffInstruction
	}
	if !job.Commands {
		instructions += commandsOffInstruction
	}
	if !job.Memory {
		instructions += memoryOffInstruction
	}
	if !webOn || !job.Commands || !job.Memory {
		instructions += switchedOffInstruction
	}
	if !job.Memory {
		return instructions, nil
	}
	memory, err := r.store.Memory(ctx)
	if err != nil {
		return "", err
	}
	return instructions + notesBlock(memory.Notes), nil
}

type Settings interface {
	Setting(ctx context.Context, key string) (value string, set bool, err error)
}

func Instructions(ctx context.Context, settings Settings) (current, starting string, err error) {
	called, _, err := settings.Setting(ctx, AgentNameSetting)
	if err != nil {
		return "", "", err
	}
	starting = strings.Replace(StandingInstructions, defaultAgentName, cmp.Or(called, defaultAgentName), 1)
	own, _, err := settings.Setting(ctx, InstructionsSetting)
	if err != nil {
		return "", "", err
	}
	return cmp.Or(own, starting), starting, nil
}

func (r *Runner) askOnce(ctx context.Context, request llm.Request, progress *live.Run) (string, *llm.End, error) {
	progress.Begin(live.SourceThinking)
	var text strings.Builder
	replying := false
	var end *llm.End
	for piece, err := range r.model.Stream(ctx, request) {
		if err != nil {
			return "", nil, err
		}
		text.WriteString(piece.Text)
		switch {
		case replying:
			progress.Write(piece.Text)
		case strings.TrimSpace(text.String()) != "":
			replying = true
			progress.Begin(live.SourceReply)
			progress.Write(text.String())
		default:
			progress.Write(piece.Thinking)
		}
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
