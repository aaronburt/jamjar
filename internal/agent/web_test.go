package agent

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

type fakeGate struct {
	mu        sync.Mutex
	off       bool
	noModel   bool
	commands  bool
	verdicts  []outside.Verdict
	questions []outside.Question
	calls     []string
	onCheck   func()
}

func (g *fakeGate) Open(_ context.Context, checked bool) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.off && !(checked && g.noModel), nil
}

func (g *fakeGate) Tools(ctx context.Context, checked bool) ([]outside.Tool, error) {
	if open, _ := g.Open(ctx, checked); !open {
		return nil, nil
	}
	return []outside.Tool{{Server: outside.ServerWeb, Name: "web_search", Parameters: json.RawMessage(`{"type":"object"}`)}}, nil
}

func (g *fakeGate) Check(_ context.Context, question outside.Question) outside.Verdict {
	if g.onCheck != nil {
		g.onCheck()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.questions = append(g.questions, question)
	return g.verdicts[len(g.questions)-1]
}

func (g *fakeGate) Call(_ context.Context, tool string, arguments json.RawMessage) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, tool+" "+string(arguments))
	return "found it", false
}

func (g *fakeGate) ChecksCommands(context.Context) (bool, error) {
	return g.commands, nil
}

func (g *fakeGate) called() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.calls...)
}

func (g *fakeGate) setOff(off bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.off = off
}

func (g *fakeGate) asked() []outside.Question {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]outside.Question(nil), g.questions...)
}

var (
	allowed = outside.Verdict{Verdict: store.VerdictAllowed}
	refused = outside.Verdict{Verdict: store.VerdictRefused, Note: "Search for the weather."}
	unclear = outside.Verdict{Verdict: store.VerdictUnclear, Note: "The classifier could not decide."}
)

func search(id, words string) llm.ToolCall {
	return llm.ToolCall{ID: id, Name: "web_search", Arguments: `{"words":"` + words + `","reason":"Find ` + words + `"}`}
}

func newWebWorld(t *testing.T, gate *fakeGate, turns ...[]llm.ToolCall) *world {
	t.Helper()
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call > len(turns) {
			return reply{text: "Finished"}
		}
		return reply{calls: turns[call-1]}
	}, echoTool())
	w.runner.gate = gate
	return w
}

func (w *world) checks(id int64) []store.Check {
	w.t.Helper()
	checks, err := w.store.JobChecks(context.Background(), id)
	require.NoError(w.t, err)
	return checks
}

func (w *world) results(id int64) []string {
	w.t.Helper()
	var results []string
	for _, message := range w.messages(id) {
		if message.Role == store.RoleTool {
			results = append(results, message.Text)
		}
	}
	return results
}

func (w *world) answer(job store.Job, answer string) {
	w.t.Helper()
	checks := w.checks(job.ID)
	_, _, err := w.store.AnswerCheck(context.Background(), job.ID, checks[len(checks)-1].ID, answer, noon)
	require.NoError(w.t, err)
	w.runner.Wake()
}

func turn(calls ...llm.ToolCall) []llm.ToolCall {
	return calls
}

func TestAnAllowedWebCallRunsWithoutItsReason(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{allowed}}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{`web_search {"words":"rain"}`}, gate.called())
	assert.Equal(t, []string{"found it"}, w.results(job.ID))
	require.Len(t, gate.asked(), 1)
	question := gate.asked()[0]
	assert.Equal(t, []string{"What is the weather?"}, question.OwnerMessages)
	assert.Equal(t, "Find rain", question.StatedReason)
	assert.Nil(t, question.EarlierRefusal)
	checks := w.checks(job.ID)
	require.Len(t, checks, 1)
	assert.Equal(t, store.VerdictAllowed, checks[0].Verdict)
	assert.True(t, checks[0].Started)
}

func TestAWebCallWithoutAReasonIsNotChecked(t *testing.T) {
	gate := &fakeGate{}
	w := newWebWorld(t, gate, turn(llm.ToolCall{ID: "c1", Name: "web_search", Arguments: `{"words":"rain"}`}))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.asked())
	assert.Empty(t, gate.called())
	assert.Equal(t, []string{missingReasonResult}, w.results(job.ID))
}

func TestOneRefusalIsToldToTheAgentWhichMayTryAgain(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{refused, allowed, refused}}
	w := newWebWorld(t, gate, turn(search("c1", "shoes")), turn(search("c2", "rain")), turn(search("c3", "hats")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{`web_search {"words":"rain"}`}, gate.called())
	assert.Equal(t, []string{"This call was not allowed. Search for the weather.", "found it", "This call was not allowed. Search for the weather."}, w.results(job.ID))
	require.Len(t, gate.asked(), 3)
	assert.Equal(t, &outside.Refusal{Tool: "web_search", Arguments: json.RawMessage(`{"words":"shoes"}`), Guidance: "Search for the weather."}, gate.asked()[1].EarlierRefusal)
	assert.Nil(t, gate.asked()[2].EarlierRefusal)
}

func TestTwoRefusalsInARowMakeTheJobWaitEvenWithACommandBetween(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{refused, refused}}
	w := newWebWorld(t, gate, turn(search("c1", "shoes")), turn(command("c2", "ls")), turn(search("c3", "hats")))
	w.start()

	job := w.newJob("What is the weather?")
	waiting := w.waitForStatus(job.ID, store.StatusWaiting)

	assert.Equal(t, askingWebNote, waiting.StatusNote)
	assert.Empty(t, gate.called())
	checks := w.checks(job.ID)
	require.Len(t, checks, 2)
	assert.False(t, checks[0].Pending)
	assert.True(t, checks[1].Pending)
}

func TestTheOwnerChoosesHowManyRefusalsItTakesToBeAsked(t *testing.T) {
	for asked, number := range []string{"1", "2", "3"} {
		gate := &fakeGate{verdicts: []outside.Verdict{refused, refused, refused, refused}}
		w := newWebWorld(t, gate, turn(search("c1", "shoes"), search("c2", "boots")), turn(search("c3", "hats")), turn(search("c4", "scarves")))
		w.set(AskAfter, number)
		w.start()

		job := w.newJob("What is the weather?")
		w.waitForStatus(job.ID, store.StatusWaiting)

		assert.Len(t, w.model.seen(), asked+1)
	}
}

func TestRefusalsInOneReplyCountAsOne(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{refused, refused}}
	w := newWebWorld(t, gate, turn(search("c1", "shoes"), search("c2", "hats")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Len(t, w.results(job.ID), 2)
}

func TestAnUndecidedCallWaitsAndTheOwnersAllowRunsItThenTheRest(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain"), command("c2", "ls")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	assert.Empty(t, gate.called())
	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{`web_search {"words":"rain"}`}, gate.called())
	assert.Equal(t, []string{"found it", "ran ls"}, w.results(job.ID))
}

func TestAWaitingCallSurvivesARestart(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	w.start()
	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	w.stop()
	w.start()
	assert.Equal(t, store.StatusWaiting, w.job(job.ID).Status)

	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{"found it"}, w.results(job.ID))
}

func TestARestartBeforeTheJobWasMarkedWaitingStillAsksTheOwner(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	w.start()
	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	w.stop()
	require.NoError(t, w.store.SetJobStatus(context.Background(), job.ID, store.StatusRunning, noon))

	w.start()
	w.waitForStatus(job.ID, store.StatusWaiting)
	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{"found it"}, w.results(job.ID))
}

func TestACallCutOffByARestartIsNotSentAgain(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	w.start()
	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	w.stop()
	check := w.checks(job.ID)[0]
	_, _, err := w.store.AnswerCheck(context.Background(), job.ID, check.ID, store.AnswerAllowed, noon)
	require.NoError(t, err)
	require.NoError(t, w.store.StartCheck(context.Background(), check.ID))

	w.start()
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.called())
	assert.Equal(t, []string{interruptedResult}, w.results(job.ID))
}

func TestADeniedCallIsToldToTheAgentAndStartsTheCountAfresh(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{refused, refused, refused}}
	w := newWebWorld(t, gate, turn(search("c1", "shoes")), turn(search("c2", "hats")), turn(search("c3", "socks")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	w.answer(job, store.AnswerDenied)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.called())
	results := w.results(job.ID)
	require.Len(t, results, 3)
	assert.Equal(t, deniedResult, results[1])
	assert.Equal(t, "This call was not allowed. Search for the weather.", results[2])
}

func TestWritingInsteadOfAnsweringDeniesTheCallAndSkipsTheRest(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain"), command("c2", "ls")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	_, _, _, err := w.store.AddOwnerMessage(context.Background(), job.ID, store.NewMessage{Text: "Just guess"}, noon)
	require.NoError(t, err)
	w.runner.Wake()
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.called())
	assert.Equal(t, []string{deniedResult, skippedResult}, w.results(job.ID))
	requests := w.model.seen()
	last := requests[len(requests)-1].Messages
	assert.Equal(t, "Just guess", last[len(last)-1].Text)
}

func TestWritingWhileTheCallIsBeingCheckedDeniesIt(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	gate.onCheck = func() {
		_, _, _, err := w.store.AddOwnerMessage(context.Background(), 1, store.NewMessage{Text: "Just guess"}, noon)
		assert.NoError(t, err)
	}
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.called())
	assert.Equal(t, []string{deniedResult}, w.results(job.ID))
	assert.Equal(t, store.AnswerDenied, w.checks(job.ID)[0].Answer)
}

func TestSwitchingWebAccessOffStopsCallsOnTheirWay(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{allowed, unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	gate.onCheck = func() { gate.setOff(true) }
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.called())
	assert.Equal(t, []string{webOffResult}, w.results(job.ID))
	requests := w.model.seen()
	assert.Len(t, requests[0].Tools, 2)
	assert.Len(t, requests[1].Tools, 1)
}

func TestSwitchingWebAccessOffAlsoStopsACallTheOwnerThenAllows(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	gate.setOff(true)
	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.called())
	assert.Equal(t, []string{webOffResult}, w.results(job.ID))
}

func TestCallNumbersUsedAgainInALaterReplyKeepTheirOwnResults(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{unclear}}
	w := newWebWorld(t, gate, turn(command("call_0", "ls")), turn(search("call_0", "rain")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)
	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{"ran ls", "found it"}, w.results(job.ID))
	var told []string
	requests := w.model.seen()
	for _, message := range requests[len(requests)-1].Messages {
		if message.Role == llm.RoleTool {
			told = append(told, message.Text)
		}
	}
	assert.Equal(t, []string{"ran ls", "found it"}, told)
}

func (w *world) change(id int64, change store.JobChange) {
	w.t.Helper()
	_, found, err := w.store.ChangeJob(context.Background(), id, change)
	require.NoError(w.t, err)
	require.True(w.t, found)
}

func (w *world) uncheckedJob(text string) store.Job {
	w.t.Helper()
	job, _, err := w.store.CreateJob(context.Background(), store.NewJob{Title: text, Model: testModel, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: text}}, noon)
	require.NoError(w.t, err)
	w.runner.Wake()
	return job
}

func TestWithTheSafetyCheckOffEveryWebCallWaitsForTheOwner(t *testing.T) {
	gate := &fakeGate{noModel: true}
	w := newWebWorld(t, gate, turn(search("c1", "rain")), turn(search("c2", "snow")))
	w.start()

	job := w.uncheckedJob("What is the weather?")
	waiting := w.waitForStatus(job.ID, store.StatusWaiting)
	assert.Equal(t, askingWebNote, waiting.StatusNote)
	assert.Empty(t, gate.called())
	check := w.checks(job.ID)[0]
	assert.Equal(t, store.VerdictUnchecked, check.Verdict)
	assert.Empty(t, check.Note)

	w.answer(job, store.AnswerAllowed)
	require.Eventually(t, func() bool { return len(w.checks(job.ID)) == 2 && w.job(job.ID).Status == store.StatusWaiting }, 5*time.Second, 5*time.Millisecond)
	w.answer(job, store.AnswerDenied)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{`web_search {"words":"rain"}`}, gate.called())
	assert.Equal(t, []string{"found it", deniedResult}, w.results(job.ID))
	assert.Empty(t, gate.asked())
}

func TestSwitchingTheSafetyCheckCountsFromTheNextWebCall(t *testing.T) {
	var w *world
	gate := &fakeGate{verdicts: []outside.Verdict{allowed}}
	gate.onCheck = func() {
		off := false
		w.change(1, store.JobChange{SafetyCheck: &off})
	}
	w = newWebWorld(t, gate, turn(search("c1", "rain"), search("c2", "snow")))
	w.start()

	job := w.newJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)

	assert.Equal(t, []string{`web_search {"words":"rain"}`}, gate.called())
	assert.Equal(t, store.VerdictUnchecked, w.checks(job.ID)[1].Verdict)
}

func TestWebAccessOffStillBlocksACallTheOwnerAllowed(t *testing.T) {
	gate := &fakeGate{}
	w := newWebWorld(t, gate, turn(search("c1", "rain")))
	w.start()
	job := w.uncheckedJob("What is the weather?")
	w.waitForStatus(job.ID, store.StatusWaiting)

	gate.setOff(true)
	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Empty(t, gate.called())
	assert.Equal(t, []string{webOffResult}, w.results(job.ID))
}
