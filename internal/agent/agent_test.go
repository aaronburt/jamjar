package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

const testModel = "openai/test-model"

var noon = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

type reply struct {
	text     string
	thinking string
	calls    []llm.ToolCall
	cutOff   bool
	err      error
}

type fakeModel struct {
	mu       sync.Mutex
	requests []llm.Request
	answer   func(ctx context.Context, call int, request llm.Request) reply
}

func (m *fakeModel) Stream(ctx context.Context, request llm.Request) iter.Seq2[llm.Piece, error] {
	return func(yield func(llm.Piece, error) bool) {
		m.mu.Lock()
		m.requests = append(m.requests, request)
		call := len(m.requests)
		m.mu.Unlock()
		answer := m.answer(ctx, call, request)
		if answer.err != nil {
			yield(llm.Piece{}, answer.err)
			return
		}
		half := len(answer.text) / 2
		for _, piece := range []string{answer.text[:half], answer.text[half:]} {
			if piece != "" && !yield(llm.Piece{Text: piece}, nil) {
				return
			}
		}
		yield(llm.Piece{End: &llm.End{InputTokens: 100 + call, OutputTokens: call, ToolCalls: answer.calls, CutOff: answer.cutOff, Thinking: answer.thinking}}, nil)
	}
}

func (m *fakeModel) seen() []llm.Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]llm.Request(nil), m.requests...)
}

type world struct {
	t      *testing.T
	store  *store.Store
	model  *fakeModel
	live   *live.Hub
	runner *Runner
	mu     sync.Mutex
	waits  []time.Duration
	cancel context.CancelFunc
	done   chan error
}

func newWorld(t *testing.T, answer func(ctx context.Context, call int, request llm.Request) reply, tools ...Tool) *world {
	t.Helper()
	database, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "jamjar.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	w := &world{t: t, store: database, model: &fakeModel{answer: answer}, live: live.NewHub(database, logger)}
	w.runner = New(Config{
		Store:  database,
		Model:  w.model,
		Tools:  tools,
		Live:   w.live,
		Logger: logger,
		Now:    func() time.Time { return noon },
		Wait: func(ctx context.Context, wait time.Duration) error {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.waits = append(w.waits, wait)
			return ctx.Err()
		},
	})
	return w
}

func (w *world) set(limit Limit, number string) {
	w.t.Helper()
	require.NoError(w.t, w.store.SetSetting(context.Background(), limit.Setting, number, noon))
}

func (w *world) start() {
	w.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.done = make(chan error, 1)
	go func() { w.done <- w.runner.Run(ctx) }()
	w.t.Cleanup(w.stop)
}

func (w *world) stop() {
	if w.cancel == nil {
		return
	}
	w.cancel()
	w.cancel = nil
	select {
	case err := <-w.done:
		assert.NoError(w.t, err)
	case <-time.After(5 * time.Second):
		w.t.Error("the runner did not stop")
	}
}

func (w *world) newJob(text string) store.Job {
	w.t.Helper()
	job, _, err := w.store.CreateJob(context.Background(), store.NewJob{Title: text, Model: testModel, Thinking: "high", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: text}}, noon)
	require.NoError(w.t, err)
	w.runner.Wake()
	return job
}

func (w *world) job(id int64) store.Job {
	w.t.Helper()
	job, found, err := w.store.FindJob(context.Background(), id)
	require.NoError(w.t, err)
	require.True(w.t, found)
	return job
}

func (w *world) waitForStatus(id int64, status string) store.Job {
	w.t.Helper()
	require.Eventually(w.t, func() bool { return w.job(id).Status == status }, 5*time.Second, 5*time.Millisecond,
		"job %d never became %s", id, status)
	return w.job(id)
}

func (w *world) messages(id int64) []store.Message {
	w.t.Helper()
	messages, err := w.store.JobMessages(context.Background(), id)
	require.NoError(w.t, err)
	return messages
}

func (w *world) waited() []time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]time.Duration(nil), w.waits...)
}

func commandTool(run func(ctx context.Context, jobID int64, arguments json.RawMessage) (Result, error)) Tool {
	return Tool{
		Name:        "run_command",
		Description: "Run a shell command.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"}},"required":["command"]}`),
		Run: func(ctx context.Context, jobID int64, arguments json.RawMessage, _ func(text string)) (Result, error) {
			return run(ctx, jobID, arguments)
		},
	}
}

func command(id, line string) llm.ToolCall {
	return llm.ToolCall{ID: id, Name: "run_command", Arguments: `{"command":"` + line + `"}`}
}

func echoTool() Tool {
	return commandTool(func(_ context.Context, _ int64, arguments json.RawMessage) (Result, error) {
		var input struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal(arguments, &input); err != nil {
			return Result{}, err
		}
		return Result{Output: "ran " + input.Command}, nil
	})
}

func plain(text string) func(context.Context, int, llm.Request) reply {
	return func(context.Context, int, llm.Request) reply { return reply{text: text} }
}

func TestAPlainReplyIsStoredAndEndsTheJobAsDone(t *testing.T) {
	w := newWorld(t, plain("Hello there"))
	w.start()

	job := w.newJob("Say hello")

	ended := w.waitForStatus(job.ID, store.StatusDone)
	assert.Empty(t, ended.StatusNote)
	messages := w.messages(job.ID)
	require.Len(t, messages, 2)
	assert.Equal(t, store.RoleAgent, messages[1].Role)
	assert.Equal(t, "Hello there", messages[1].Text)
	assert.JSONEq(t, `{"text":"Hello there","tool_calls":[]}`, messages[1].Content)
	require.NotNil(t, messages[1].InputTokens)
	assert.Equal(t, 101, *messages[1].InputTokens)
	assert.Equal(t, 1, *messages[1].OutputTokens)

	requests := w.model.seen()
	require.Len(t, requests, 1)
	assert.Equal(t, testModel, requests[0].Model)
	assert.Equal(t, "high", requests[0].Thinking)
	assert.Equal(t, StandingInstructions+visualReplies, requests[0].System)
	assert.Equal(t, 8192, requests[0].MaxOutputTokens)
	assert.Equal(t, 5*time.Minute, requests[0].Patience)
	assert.Empty(t, requests[0].Tools)
	assert.Equal(t, []llm.Message{{Role: llm.RoleUser, Text: "Say hello"}}, requests[0].Messages)
}

const visualReplies = chartInstruction + visualInstruction

func TestTheStandingInstructionsAreTheApprovedWords(t *testing.T) {
	assert.Equal(t, "You are Jammy, an agent that carries out jobs for its owner on the owner's own server. Use the tools you are given to do the work, step by step, and check each result before relying on it. When the job is finished, answer without calling a tool. Your answers are shown with Markdown formatting. When you cannot go on without something from the owner, call ask_owner with your question. Say plainly what you did and anything you could not do.", StandingInstructions)
}

func TestToolsAskedForRunInOrderAndTheirResultsGoBackToTheModel(t *testing.T) {
	var mu sync.Mutex
	var ran []string
	var jobIDs []int64
	tool := commandTool(func(_ context.Context, jobID int64, arguments json.RawMessage) (Result, error) {
		mu.Lock()
		defer mu.Unlock()
		ran = append(ran, string(arguments))
		jobIDs = append(jobIDs, jobID)
		return Result{Output: "output " + string(rune('0'+len(ran))), Failed: len(ran) == 2}, nil
	})
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{text: "Checking.", calls: []llm.ToolCall{command("c1", "ls"), command("c2", "pwd")}}
		}
		return reply{text: "All done."}
	}, tool)
	w.start()

	job := w.newJob("What is here?")

	w.waitForStatus(job.ID, store.StatusDone)
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{`{"command":"ls"}`, `{"command":"pwd"}`}, ran)
	assert.Equal(t, []int64{job.ID, job.ID}, jobIDs)
	messages := w.messages(job.ID)
	require.Len(t, messages, 5)
	assert.JSONEq(t, `{"text":"Checking.","tool_calls":[{"id":"c1","name":"run_command","arguments":{"command":"ls"}},{"id":"c2","name":"run_command","arguments":{"command":"pwd"}}]}`, messages[1].Content)
	assert.Equal(t, store.RoleTool, messages[2].Role)
	assert.Equal(t, "output 1", messages[2].Text)
	assert.JSONEq(t, `{"tool_call_id":"c1","name":"run_command","output":"output 1","is_error":false}`, messages[2].Content)
	assert.JSONEq(t, `{"tool_call_id":"c2","name":"run_command","output":"output 2","is_error":true}`, messages[3].Content)
	assert.Nil(t, messages[2].InputTokens)
	assert.Equal(t, "All done.", messages[4].Text)

	requests := w.model.seen()
	require.Len(t, requests, 2)
	require.Len(t, requests[0].Tools, 1)
	assert.Equal(t, llm.Tool{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters}, requests[0].Tools[0])
	require.Len(t, requests[1].Messages, 4)
	assert.Equal(t, llm.RoleAssistant, requests[1].Messages[1].Role)
	assert.Equal(t, "Checking.", requests[1].Messages[1].Text)
	require.Len(t, requests[1].Messages[1].ToolCalls, 2)
	assert.Equal(t, "c1", requests[1].Messages[1].ToolCalls[0].ID)
	assert.JSONEq(t, `{"command":"ls"}`, requests[1].Messages[1].ToolCalls[0].Arguments)
	assert.Equal(t, llm.Message{Role: llm.RoleTool, ToolCallID: "c1", Text: "output 1"}, requests[1].Messages[2])
	assert.Equal(t, llm.Message{Role: llm.RoleTool, ToolCallID: "c2", Text: "output 2", IsError: true}, requests[1].Messages[3])
}

func TestAnUnknownToolOrBadArgumentsSendAnErrorBackToTheModel(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{calls: []llm.ToolCall{
				{ID: "c1", Name: "fly_to_moon", Arguments: `{}`},
				{ID: "c2", Name: "run_command", Arguments: `{"command":`},
				{ID: "c3", Name: "run_command", Arguments: `"ls"`},
			}}
		}
		return reply{text: "Sorry."}
	}, echoTool())
	w.start()

	job := w.newJob("Try it")

	w.waitForStatus(job.ID, store.StatusDone)
	messages := w.messages(job.ID)
	require.Len(t, messages, 6)
	assert.JSONEq(t, `{"text":"","tool_calls":[{"id":"c1","name":"fly_to_moon","arguments":{}},{"id":"c2","name":"run_command","arguments":{}},{"id":"c3","name":"run_command","arguments":{}}]}`, messages[1].Content)
	assert.JSONEq(t, `{"tool_call_id":"c1","name":"fly_to_moon","output":"There is no tool named fly_to_moon.","is_error":true}`, messages[2].Content)
	assert.JSONEq(t, `{"tool_call_id":"c2","name":"run_command","output":"The arguments for this tool call were not a JSON object.","is_error":true}`, messages[3].Content)
	assert.JSONEq(t, `{"tool_call_id":"c3","name":"run_command","output":"The arguments for this tool call were not a JSON object.","is_error":true}`, messages[4].Content)
}

func TestALongToolResultIsCutInTheMiddle(t *testing.T) {
	long := strings.Repeat("a", 20000) + strings.Repeat("b", 10000) + strings.Repeat("c", 20000)
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{calls: []llm.ToolCall{command("c1", "cat big")}}
		}
		return reply{text: "Read it."}
	}, commandTool(func(context.Context, int64, json.RawMessage) (Result, error) {
		return Result{Output: long}, nil
	}))
	w.start()

	job := w.newJob("Read the big file")

	w.waitForStatus(job.ID, store.StatusDone)
	output := w.messages(job.ID)[2].Text
	assert.Equal(t, strings.Repeat("a", 16000)+"\n[18,000 characters left out]\n"+strings.Repeat("c", 16000), output)
}

func TestAFailedModelCallIsRetriedAfterGrowingWaits(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call <= 2 {
			return reply{err: &llm.Error{Message: "slow down", Retryable: true}}
		}
		return reply{text: "Here now."}
	})
	w.start()

	job := w.newJob("Say hello")

	w.waitForStatus(job.ID, store.StatusDone)
	assert.Equal(t, []time.Duration{2 * time.Second, 8 * time.Second}, w.waited())
	assert.Len(t, w.model.seen(), 3)
	assert.Len(t, w.messages(job.ID), 2)
}

func TestAfterThreeRetriesTheJobFailsWithTheProvidersReason(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply {
		return reply{err: &llm.Error{Message: "the provider is down", Retryable: true}}
	})
	w.start()

	job := w.newJob("Say hello")

	failed := w.waitForStatus(job.ID, store.StatusFailed)
	assert.Equal(t, "the provider is down", failed.StatusNote)
	assert.Equal(t, []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second}, w.waited())
	assert.Len(t, w.model.seen(), 4)
}

func TestAFailureARetryCannotFixFailsTheJobAtOnce(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply {
		return reply{err: &llm.Error{Message: "that key is not valid"}}
	})
	w.start()

	job := w.newJob("Say hello")

	failed := w.waitForStatus(job.ID, store.StatusFailed)
	assert.Equal(t, "that key is not valid", failed.StatusNote)
	assert.Empty(t, w.waited())
	assert.Len(t, w.model.seen(), 1)
}

func TestAReplyCutOffAtTheLengthLimitFailsTheJobAndSaysSo(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply {
		return reply{text: "This reply never fin", cutOff: true}
	})
	w.start()

	job := w.newJob("Write a lot")

	failed := w.waitForStatus(job.ID, store.StatusFailed)
	assert.Equal(t, "The model's reply was cut off at 8,192 tokens.", failed.StatusNote)
	assert.Len(t, w.messages(job.ID), 1)
}

func TestTheLimitsOnAReplyFollowTheSettings(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call <= 5 {
			return reply{err: &llm.Error{Message: "the provider is down", Retryable: true}}
		}
		return reply{text: "This reply never fin", cutOff: true}
	})
	w.set(Retries, "5")
	w.set(ReplyLength, "20000")
	w.set(store.ReplyWait, "90")
	w.start()

	failed := w.waitForStatus(w.newJob("Write a lot").ID, store.StatusFailed)

	assert.Equal(t, "The model's reply was cut off at 20,000 tokens.", failed.StatusNote)
	assert.Equal(t, []time.Duration{2 * time.Second, 8 * time.Second, 30 * time.Second, 30 * time.Second, 30 * time.Second}, w.waited())
	assert.Equal(t, 20000, w.model.seen()[0].MaxOutputTokens)
	assert.Equal(t, 90*time.Second, w.model.seen()[0].Patience)
}

func TestAStepsOutputIsCutWhereTheOwnerChose(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{calls: []llm.ToolCall{command("c1", "ls")}}
		}
		return reply{text: "Done."}
	}, commandTool(func(context.Context, int64, json.RawMessage) (Result, error) {
		return Result{Output: strings.Repeat("a", 6000)}, nil
	}))
	w.set(StepOutput, "4000")
	w.start()

	job := w.newJob("List")
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Contains(t, w.messages(job.ID)[2].Text, "\n[2,000 characters left out]\n")
}

func TestARunPausesAfterFiftyModelCallsAndAReplyStartsAFreshRun(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 75 {
			return reply{text: "Finished at last."}
		}
		return reply{calls: []llm.ToolCall{command("c", "ls")}}
	}, echoTool())
	w.start()

	job := w.newJob("Loop for a while")

	paused := w.waitForStatus(job.ID, store.StatusWaiting)
	assert.Equal(t, "Paused after 50 model calls. Reply to continue.", paused.StatusNote)
	assert.Len(t, w.model.seen(), 50)

	_, _, _, err := w.store.AddOwnerMessage(context.Background(), job.ID, store.NewMessage{Text: "Carry on"}, noon)
	require.NoError(t, err)
	w.runner.Wake()

	done := w.waitForStatus(job.ID, store.StatusDone)
	assert.Empty(t, done.StatusNote)
	assert.Len(t, w.model.seen(), 75)
}

func TestAfterARestartARunningJobCarriesOnAndAnInterruptedCommandIsNotRunAgain(t *testing.T) {
	var ran atomic.Int64
	w := newWorld(t, plain("Picked up where I left off."), commandTool(func(context.Context, int64, json.RawMessage) (Result, error) {
		ran.Add(1)
		return Result{}, nil
	}))
	ctx := context.Background()
	job, _, err := w.store.CreateJob(ctx, store.NewJob{Title: "Tidy up", Model: testModel, SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: "Tidy up"}}, noon)
	require.NoError(t, err)
	_, claimed, err := w.store.ClaimQueuedJob(ctx, noon)
	require.NoError(t, err)
	require.True(t, claimed)
	_, err = w.store.AddAgentMessage(ctx, job.ID, "Removing.", `{"text":"Removing.","tool_calls":[{"id":"c1","name":"run_command","arguments":{"command":"ls"}},{"id":"c2","name":"run_command","arguments":{"command":"rm old"}}]}`, 10, 5, noon)
	require.NoError(t, err)
	_, err = w.store.AddToolMessage(ctx, job.ID, "old", `{"tool_call_id":"c1","name":"run_command","output":"old","is_error":false}`, noon)
	require.NoError(t, err)

	w.start()

	w.waitForStatus(job.ID, store.StatusDone)
	assert.Zero(t, ran.Load())
	messages := w.messages(job.ID)
	require.Len(t, messages, 5)
	assert.JSONEq(t, `{"tool_call_id":"c2","name":"run_command","output":"This command was interrupted by a restart. It may or may not have finished.","is_error":true}`, messages[3].Content)
	requests := w.model.seen()
	require.Len(t, requests, 1)
	require.Len(t, requests[0].Messages, 4)
	assert.Equal(t, llm.Message{Role: llm.RoleTool, ToolCallID: "c2", Text: "This command was interrupted by a restart. It may or may not have finished.", IsError: true}, requests[0].Messages[3])
}

func TestAToolCallLeftUnfinishedBeforeTheOwnersReplyIsReportedToTheModelAsUnfinished(t *testing.T) {
	w := newWorld(t, plain("Understood."), echoTool())
	ctx := context.Background()
	job, _, err := w.store.CreateJob(ctx, store.NewJob{Title: "Tidy up", Model: testModel, SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: "Tidy up"}}, noon)
	require.NoError(t, err)
	_, _, err = w.store.ClaimQueuedJob(ctx, noon)
	require.NoError(t, err)
	_, err = w.store.AddAgentMessage(ctx, job.ID, "Removing.", `{"text":"Removing.","tool_calls":[{"id":"c1","name":"run_command","arguments":{"command":"rm old"}}]}`, 10, 5, noon)
	require.NoError(t, err)
	_, _, err = w.store.StopJob(ctx, job.ID, noon)
	require.NoError(t, err)
	_, _, _, err = w.store.AddOwnerMessage(ctx, job.ID, store.NewMessage{Text: "Actually, keep it"}, noon)
	require.NoError(t, err)

	w.start()

	w.waitForStatus(job.ID, store.StatusDone)
	assert.Len(t, w.messages(job.ID), 5)
	requests := w.model.seen()
	require.Len(t, requests, 1)
	assert.Equal(t, []llm.Message{
		{Role: llm.RoleUser, Text: "Tidy up"},
		{Role: llm.RoleAssistant, Text: "Removing.", ToolCalls: []llm.ToolCall{{ID: "c1", Name: "run_command", Arguments: `{"command":"rm old"}`}}},
		{Role: llm.RoleTool, ToolCallID: "c1", Text: "This tool call did not finish. It may or may not have run.", IsError: true},
		{Role: llm.RoleUser, Text: "Actually, keep it"},
	}, requests[0].Messages)
}

func TestAMessageAddedMidRunIsSeenAtTheNextStep(t *testing.T) {
	var w *world
	w = newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{calls: []llm.ToolCall{command("c1", "ls")}}
		}
		return reply{text: "Noted."}
	}, commandTool(func(ctx context.Context, jobID int64, _ json.RawMessage) (Result, error) {
		_, _, _, err := w.store.AddOwnerMessage(ctx, jobID, store.NewMessage{Text: "Also check the logs"}, noon)
		return Result{Output: "a.txt"}, err
	}))
	w.start()

	job := w.newJob("What is here?")

	w.waitForStatus(job.ID, store.StatusDone)
	requests := w.model.seen()
	require.Len(t, requests, 2)
	assert.Equal(t, []llm.Message{
		{Role: llm.RoleUser, Text: "What is here?"},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "c1", Name: "run_command", Arguments: `{"command":"ls"}`}}},
		{Role: llm.RoleTool, ToolCallID: "c1", Text: "a.txt"},
		{Role: llm.RoleUser, Text: "Also check the logs"},
	}, requests[1].Messages)
}

func TestAMessageAddedWhileTheLastReplyWasBeingWrittenKeepsTheJobGoing(t *testing.T) {
	var w *world
	var jobID int64
	w = newWorld(t, func(ctx context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			_, _, _, err := w.store.AddOwnerMessage(ctx, jobID, store.NewMessage{Text: "One more thing"}, noon)
			return reply{text: "All done.", err: err}
		}
		return reply{text: "Done that too."}
	})
	job, _, err := w.store.CreateJob(context.Background(), store.NewJob{Title: "Do it", Model: testModel, SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: "Do it"}}, noon)
	require.NoError(t, err)
	jobID = job.ID

	w.start()

	require.Eventually(t, func() bool { return len(w.model.seen()) == 2 }, 5*time.Second, 5*time.Millisecond)
	w.waitForStatus(job.ID, store.StatusDone)
	messages := w.messages(job.ID)
	require.Len(t, messages, 4)
	assert.Equal(t, "Done that too.", messages[3].Text)
}

func TestStoppingAJobCancelsItsModelCallAtOnce(t *testing.T) {
	calling := make(chan struct{})
	cancelled := make(chan struct{})
	w := newWorld(t, func(ctx context.Context, _ int, _ llm.Request) reply {
		close(calling)
		<-ctx.Done()
		close(cancelled)
		return reply{err: ctx.Err()}
	})
	w.start()
	job := w.newJob("Think for a long time")
	<-calling

	_, outcome, err := w.store.StopJob(context.Background(), job.ID, noon)
	require.NoError(t, err)
	require.Equal(t, store.Ended, outcome)
	w.runner.Cancel(job.ID)

	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the model call was not cancelled")
	}
	w.stop()
	assert.Equal(t, store.StatusStopped, w.job(job.ID).Status)
	assert.Len(t, w.messages(job.ID), 1)
}

func TestStoppingAJobCancelsItsCommandAtOnce(t *testing.T) {
	running := make(chan struct{})
	w := newWorld(t, func(context.Context, int, llm.Request) reply {
		return reply{calls: []llm.ToolCall{command("c1", "sleep 1000")}}
	}, commandTool(func(ctx context.Context, _ int64, _ json.RawMessage) (Result, error) {
		close(running)
		<-ctx.Done()
		return Result{}, ctx.Err()
	}))
	w.start()
	job := w.newJob("Sleep")
	<-running

	_, _, err := w.store.StopJob(context.Background(), job.ID, noon)
	require.NoError(t, err)
	w.runner.Cancel(job.ID)

	w.stop()
	stopped := w.job(job.ID)
	assert.Equal(t, store.StatusStopped, stopped.Status)
	assert.Empty(t, stopped.StatusNote)
	assert.Len(t, w.messages(job.ID), 2)
}

func TestAtMostThreeJobsRunAtOnceOldestFirst(t *testing.T) {
	release := make(chan struct{})
	w := newWorld(t, func(ctx context.Context, _ int, _ llm.Request) reply {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return reply{text: "Done."}
	})
	var jobs []store.Job
	for _, text := range []string{"one", "two", "three", "four"} {
		job, _, err := w.store.CreateJob(context.Background(), store.NewJob{Title: text, Model: testModel, SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: text}}, noon)
		require.NoError(t, err)
		jobs = append(jobs, job)
	}

	w.start()

	require.Eventually(t, func() bool { return len(w.model.seen()) == 3 }, 5*time.Second, 5*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	assert.Len(t, w.model.seen(), 3)
	for _, job := range jobs[:3] {
		assert.Equal(t, store.StatusRunning, w.job(job.ID).Status)
	}
	assert.Equal(t, store.StatusQueued, w.job(jobs[3].ID).Status)

	close(release)

	for _, job := range jobs {
		w.waitForStatus(job.ID, store.StatusDone)
	}
}

func TestAToolThatCannotRunFailsTheJobWithAPlainNote(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply {
		return reply{calls: []llm.ToolCall{command("c1", "ls")}}
	}, commandTool(func(context.Context, int64, json.RawMessage) (Result, error) {
		return Result{}, errors.New("the sandbox is not answering")
	}))
	w.start()

	job := w.newJob("What is here?")

	failed := w.waitForStatus(job.ID, store.StatusFailed)
	assert.Equal(t, "The tool run_command could not run: the sandbox is not answering", failed.StatusNote)
}

func TestAnUnexpectedFaultFailsOnlyItsOwnJob(t *testing.T) {
	w := newWorld(t, func(_ context.Context, _ int, request llm.Request) reply {
		if request.Messages[0].Text == "Break" {
			panic("something impossible happened")
		}
		return reply{text: "Fine."}
	})
	w.start()

	broken := w.newJob("Break")
	fine := w.newJob("Work")

	failed := w.waitForStatus(broken.ID, store.StatusFailed)
	assert.Equal(t, "JamJar hit an unexpected fault while running this chat.", failed.StatusNote)
	w.waitForStatus(fine.ID, store.StatusDone)
}

func TestShuttingDownLeavesARunningJobToBePickedUpAfterTheRestart(t *testing.T) {
	calling := make(chan struct{})
	w := newWorld(t, func(ctx context.Context, _ int, _ llm.Request) reply {
		close(calling)
		<-ctx.Done()
		return reply{err: ctx.Err()}
	})
	w.start()
	job := w.newJob("Think for a long time")
	<-calling

	w.stop()

	assert.Equal(t, store.StatusRunning, w.job(job.ID).Status)
	assert.Len(t, w.messages(job.ID), 1)
}

func TestAJobRestartedWhileItsStoppedRunWindsDownCanStillBeStopped(t *testing.T) {
	firstCalling := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondCalling := make(chan struct{})
	secondCancelled := make(chan struct{})
	w := newWorld(t, func(ctx context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			close(firstCalling)
			<-releaseFirst
			return reply{err: ctx.Err()}
		}
		close(secondCalling)
		<-ctx.Done()
		close(secondCancelled)
		return reply{err: ctx.Err()}
	})
	w.start()
	job := w.newJob("Think for a long time")
	<-firstCalling
	_, _, err := w.store.StopJob(context.Background(), job.ID, noon)
	require.NoError(t, err)
	w.runner.Cancel(job.ID)
	_, _, _, err = w.store.AddOwnerMessage(context.Background(), job.ID, store.NewMessage{Text: "Start again"}, noon)
	require.NoError(t, err)
	w.runner.Wake()
	<-secondCalling

	close(releaseFirst)
	time.Sleep(50 * time.Millisecond)
	w.runner.Cancel(job.ID)

	select {
	case <-secondCancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the second run was not cancelled")
	}
}

func TestStoppingWhileStillStartingUpIsNotAnError(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply { return reply{text: "unused"} })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assert.NoError(t, w.runner.Run(ctx))
}

func describeEvent(event live.Event) string {
	switch {
	case event.Job != nil:
		return "job " + event.Job.Status
	case event.Message != nil:
		return "message " + event.Message.Role + ": " + event.Message.Text
	case event.Text.Start:
		return event.Text.Source + " starts: " + event.Text.Text
	default:
		return event.Text.Source + ": " + event.Text.Text
	}
}

func (w *world) watchUntil(page *live.Page, last string) []string {
	w.t.Helper()
	var seen []string
	for {
		select {
		case event := <-page.Events:
			seen = append(seen, describeEvent(event))
			if seen[len(seen)-1] == last {
				return seen
			}
		case <-time.After(5 * time.Second):
			w.t.Fatalf("%q never arrived, only %q", last, seen)
		}
	}
}

func TestAPageWatchesRepliesCommandOutputAndStatusAsTheyHappen(t *testing.T) {
	printing := commandTool(nil)
	printing.Run = func(_ context.Context, _ int64, _ json.RawMessage, output func(text string)) (Result, error) {
		output("a.txt\n")
		output("b.txt\n")
		return Result{Output: "a.txt\nb.txt\n"}, nil
	}
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{text: "Look", calls: []llm.ToolCall{command("call_1", "ls")}}
		}
		return reply{text: "Done"}
	}, printing)
	page := w.live.Join(func() { t.Error("the page was cut off") })
	w.start()

	w.newJob("What is here?")

	assert.Equal(t, []string{
		"job running",
		"reply starts: Lo", "reply: ok",
		"message agent: Look",
		"command starts: a.txt\n", "command: b.txt\n",
		"message tool: a.txt\nb.txt\n",
		"reply starts: Do", "reply: ne",
		"message agent: Done",
		"job done",
	}, w.watchUntil(page, "job done"))
}

func TestARetriedModelCallStartsItsLiveTextAgain(t *testing.T) {
	w := newWorld(t, plain("unused"))
	w.runner.model = streams{
		{pieces: []string{"Half an "}, err: &llm.Error{Message: "overloaded", Retryable: true}},
		{pieces: []string{"A whole ", "answer"}},
	}.model()
	page := w.live.Join(func() { t.Error("the page was cut off") })
	w.start()

	w.newJob("Hello")

	assert.Equal(t, []string{
		"job running",
		"reply starts: Half an ",
		"reply starts: A whole ", "reply: answer",
		"message agent: A whole answer",
		"job done",
	}, w.watchUntil(page, "job done"))
}

func TestThinkingIsSentLiveUntilTheReplyHasWords(t *testing.T) {
	w := newWorld(t, plain("unused"))
	w.runner.model = streams{
		{thinking: []string{"They said ", "hello."}, pieces: []string{"\n\n", "Good ", "morning"}},
	}.model()
	page := w.live.Join(func() { t.Error("the page was cut off") })
	w.start()

	w.newJob("Hello")

	assert.Equal(t, []string{
		"job running",
		"thinking starts: They said ", "thinking: hello.",
		"reply starts: \n\nGood ", "reply: morning",
		"message agent: \n\nGood morning",
		"job done",
	}, w.watchUntil(page, "job done"))
}

type stream struct {
	thinking []string
	pieces   []string
	err      error
}

type streams []stream

type streamingModel struct {
	next    atomic.Int64
	streams streams
}

func (s streams) model() *streamingModel { return &streamingModel{streams: s} }

func (m *streamingModel) Stream(context.Context, llm.Request) iter.Seq2[llm.Piece, error] {
	answer := m.streams[m.next.Add(1)-1]
	return func(yield func(llm.Piece, error) bool) {
		for _, piece := range answer.thinking {
			if !yield(llm.Piece{Thinking: piece}, nil) {
				return
			}
		}
		for _, piece := range answer.pieces {
			if !yield(llm.Piece{Text: piece}, nil) {
				return
			}
		}
		if answer.err != nil {
			yield(llm.Piece{}, answer.err)
			return
		}
		yield(llm.Piece{End: &llm.End{}}, nil)
	}
}

func TestAReplysThinkingIsStoredWithItAndSentBackOnEveryLaterCall(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		switch call {
		case 1:
			return reply{text: "Checking.", thinking: "I should list the folder.", calls: []llm.ToolCall{command("c1", "ls")}}
		case 2:
			return reply{text: "One file.", thinking: "Only a.txt came back."}
		default:
			return reply{text: "Nothing more."}
		}
	}, echoTool())
	w.start()
	job := w.newJob("What is here?")
	w.waitForStatus(job.ID, store.StatusDone)

	_, _, _, err := w.store.AddOwnerMessage(context.Background(), job.ID, store.NewMessage{Text: "Anything else?"}, noon)
	require.NoError(t, err)
	w.runner.Wake()
	require.Eventually(t, func() bool { return len(w.messages(job.ID)) == 6 }, 5*time.Second, 5*time.Millisecond)
	w.waitForStatus(job.ID, store.StatusDone)

	messages := w.messages(job.ID)
	assert.Equal(t, "Checking.", messages[1].Text)
	assert.JSONEq(t, `{"text":"Checking.","thinking":"I should list the folder.","tool_calls":[{"id":"c1","name":"run_command","arguments":{"command":"ls"}}]}`, messages[1].Content)
	assert.Equal(t, "One file.", messages[3].Text)
	assert.JSONEq(t, `{"text":"One file.","thinking":"Only a.txt came back.","tool_calls":[]}`, messages[3].Content)
	assert.JSONEq(t, `{"text":"Nothing more.","tool_calls":[]}`, messages[5].Content)

	requests := w.model.seen()
	require.Len(t, requests, 3)
	assert.Equal(t, "I should list the folder.", requests[1].Messages[1].Thinking)
	require.Len(t, requests[2].Messages, 5)
	assert.Equal(t, "I should list the folder.", requests[2].Messages[1].Thinking)
	assert.Equal(t, "Only a.txt came back.", requests[2].Messages[3].Thinking)
	assert.Empty(t, requests[2].Messages[0].Thinking)
}

func TestEveryModelCallOfAJobCarriesThatJobsSessionName(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call%2 == 1 {
			return reply{calls: []llm.ToolCall{command("c", "ls")}}
		}
		return reply{text: "Done."}
	}, echoTool())
	w.start()

	first := w.newJob("One")
	w.waitForStatus(first.ID, store.StatusDone)
	second := w.newJob("Two")
	w.waitForStatus(second.ID, store.StatusDone)

	requests := w.model.seen()
	require.Len(t, requests, 4)
	assert.Equal(t, first.PublicID, requests[0].Session)
	assert.Equal(t, first.PublicID, requests[1].Session)
	assert.Equal(t, second.PublicID, requests[2].Session)
	assert.Equal(t, second.PublicID, requests[3].Session)
	assert.NotEqual(t, first.PublicID, second.PublicID)
}

func TestDeletingAWorkingJobEndsItsRunWithoutAFault(t *testing.T) {
	for _, cancelled := range []bool{true, false} {
		asked := make(chan struct{})
		deleted := make(chan struct{})
		w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
			if call == 1 {
				close(asked)
				<-deleted
			}
			return reply{text: "Done."}
		})
		page := w.live.Join(func() { assert.Fail(t, "the page was cut off") })
		w.start()
		job := w.newJob("one")
		<-asked

		_, found, err := w.store.DeleteJob(context.Background(), job.ID)
		require.NoError(t, err)
		require.True(t, found)
		if cancelled {
			w.runner.Cancel(job.ID)
		}
		close(deleted)

		next := w.newJob("two")
		w.waitForStatus(next.ID, store.StatusDone)
		w.stop()
		for len(page.Events) > 0 {
			event := <-page.Events
			if event.Job != nil && event.Job.ID == job.ID {
				assert.NotEqual(t, store.StatusFailed, event.Job.Status)
			}
		}
	}
}

func TestTheWordsForVisualAndTextRepliesAreTheApprovedOnes(t *testing.T) {
	assert.Equal(t, " The owner prefers visual answers. When numbers can be compared or change over time, show a chart, and use a table for other comparisons. Keep the words around them short. Never make up numbers to fill a chart.", visualInstruction)
	assert.Equal(t, " The owner prefers answers in words. Show a chart only when the owner asks for one, and use a table only when words would be hard to follow.", textInstruction)
}

func TestTextRepliesAreAskedForUnderTheOwnersInstructionsToo(t *testing.T) {
	for _, own := range []string{"", "Be cheerful."} {
		w := newWebWorld(t, &fakeGate{})
		require.NoError(t, w.store.SetSetting(t.Context(), ReplyStyleSetting, RepliesText, noon))
		require.NoError(t, w.store.SetSetting(t.Context(), InstructionsSetting, own, noon))
		w.start()
		job := w.limitedJob(store.NewJob{SafetyCheck: true, Web: true, Commands: true, Memory: true})
		w.waitForStatus(job.ID, store.StatusDone)

		assert.True(t, strings.HasSuffix(w.model.seen()[0].System, chartInstruction+textInstruction), w.model.seen()[0].System)
	}
}
