package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

func commandCall(id, text string) llm.ToolCall {
	return llm.ToolCall{ID: id, Name: outside.CommandTool, Arguments: `{"command":"` + text + `","description":"Do ` + text + `"}`}
}

func (w *world) limitedJob(asked store.NewJob) store.Job {
	w.t.Helper()
	asked.Title, asked.Model, asked.Message = "Look around", testModel, store.NewMessage{Text: "Look around"}
	job, _, err := w.store.CreateJob(context.Background(), asked, noon)
	require.NoError(w.t, err)
	w.runner.Wake()
	return job
}

func toolNames(request llm.Request) []string {
	var names []string
	for _, tool := range request.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestAChatIsNeverGivenAToolThatIsOffAndIsToldSo(t *testing.T) {
	for name, kind := range map[string]struct {
		web, commands, webOffEverywhere bool
		tools                           []string
		told                            string
	}{
		"everything on":      {web: true, commands: true, tools: []string{"run_command", "web_search"}},
		"commands off":       {web: true, tools: []string{"web_search"}, told: commandsOffInstruction + switchedOffInstruction},
		"web off":            {commands: true, tools: []string{"run_command"}, told: webOffInstruction + switchedOffInstruction},
		"both off":           {told: webOffInstruction + commandsOffInstruction + switchedOffInstruction},
		"web off everywhere": {web: true, commands: true, webOffEverywhere: true, tools: []string{"run_command"}, told: webOffInstruction + switchedOffInstruction},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWebWorld(t, &fakeGate{off: kind.webOffEverywhere})
			w.start()
			job := w.limitedJob(store.NewJob{SafetyCheck: true, Web: kind.web, Commands: kind.commands, Memory: true})
			w.waitForStatus(job.ID, store.StatusDone)

			request := w.model.seen()[0]
			assert.Equal(t, kind.tools, toolNames(request))
			assert.Equal(t, StandingInstructions+visualReplies+kind.told, request.System)
		})
	}
}

func TestACallToAToolThatIsOffIsRefused(t *testing.T) {
	gate := &fakeGate{}
	w := newWebWorld(t, gate, turn(commandCall("c1", "ls"), search("c2", "rain")))
	w.start()
	job := w.limitedJob(store.NewJob{SafetyCheck: true, Memory: true})
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{commandsOffResult, "There is no tool named web_search."}, w.results(job.ID))
	assert.Empty(t, gate.called())
	assert.Empty(t, gate.asked())
}

func TestACallTheOwnerAllowedIsRefusedOnceItsToolIsOff(t *testing.T) {
	off := false
	for name, kind := range map[string]struct {
		call   llm.ToolCall
		change store.JobChange
		note   string
		result string
	}{
		"web":     {search("c1", "rain"), store.JobChange{Web: &off}, askingWebNote, webOffResult},
		"command": {commandCall("c1", "ls"), store.JobChange{Commands: &off}, askingCommandNote, commandsOffResult},
	} {
		t.Run(name, func(t *testing.T) {
			gate := &fakeGate{commands: true, verdicts: []outside.Verdict{unclear}}
			w := newWebWorld(t, gate, turn(kind.call))
			w.start()
			job := w.newJob("Look around")
			assert.Equal(t, kind.note, w.waitForStatus(job.ID, store.StatusWaiting).StatusNote)
			w.change(job.ID, kind.change)
			w.answer(job, store.AnswerAllowed)
			w.waitForStatus(job.ID, store.StatusDone)

			assert.Equal(t, []string{kind.result}, w.results(job.ID))
			assert.Empty(t, gate.called())
		})
	}
}

func TestOnlyAChatWithoutCommandsMayBrowseAnyTopic(t *testing.T) {
	for _, commands := range []bool{true, false} {
		gate := &fakeGate{verdicts: []outside.Verdict{allowed}}
		w := newWebWorld(t, gate, turn(search("c1", "rain")))
		w.start()
		job := w.limitedJob(store.NewJob{SafetyCheck: true, Web: true, Commands: commands, Memory: true})
		w.waitForStatus(job.ID, store.StatusDone)

		require.Len(t, gate.asked(), 1)
		assert.Equal(t, !commands, gate.asked()[0].AnyTopic)
	}
}

func TestACommandIsJudgedOnlyWhileBothSwitchesAreOn(t *testing.T) {
	for name, kind := range map[string]struct {
		checkCommands, safetyCheck bool
		judged                     int
	}{
		"both on":              {true, true, 1},
		"commands not checked": {false, true, 0},
		"safety check off":     {true, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			gate := &fakeGate{commands: kind.checkCommands, verdicts: []outside.Verdict{allowed}}
			w := newWebWorld(t, gate, turn(commandCall("c1", "ls")))
			w.start()
			job := w.limitedJob(store.NewJob{SafetyCheck: kind.safetyCheck, Web: true, Commands: true, Memory: true})
			w.waitForStatus(job.ID, store.StatusDone)

			assert.Equal(t, []string{"ran ls"}, w.results(job.ID))
			require.Len(t, gate.asked(), kind.judged)
			if kind.judged > 0 {
				assert.JSONEq(t, `{"command":"ls"}`, string(gate.asked()[0].Arguments))
				assert.Equal(t, "Do ls", gate.asked()[0].StatedReason)
			}
		})
	}
}

func TestACommandRefusedTwiceWaitsAndRunsOnceAllowed(t *testing.T) {
	gate := &fakeGate{commands: true, verdicts: []outside.Verdict{refused, refused}}
	w := newWebWorld(t, gate, turn(commandCall("c1", "rm one")), turn(commandCall("c2", "rm two")))
	w.start()
	job := w.newJob("Tidy up")
	assert.Equal(t, askingCommandNote, w.waitForStatus(job.ID, store.StatusWaiting).StatusNote)
	assert.Len(t, w.results(job.ID), 1)

	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)
	assert.Equal(t, "ran rm two", w.results(job.ID)[1])
}

func TestAddedFilesWaitWhileCommandsAreOff(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply { return reply{text: "Done"} })
	w.runner.files = &fakeFiles{store: w.store}
	w.addFile("one")
	job := w.jobWithFiles("Read this", "one")
	off, on := false, true
	w.change(job.ID, store.JobChange{Commands: &off})
	w.start()
	w.waitForStatus(job.ID, store.StatusDone)
	assert.False(t, w.messages(job.ID)[0].Files[0].Delivered)

	w.change(job.ID, store.JobChange{Commands: &on})
	w.ownerSays(context.Background(), job.ID, "Now read it")
	require.Eventually(t, func() bool { return len(w.model.seen()) == 2 }, 5*time.Second, 5*time.Millisecond)
	w.waitForStatus(job.ID, store.StatusDone)
	assert.True(t, w.messages(job.ID)[0].Files[0].Delivered)
}

func TestTheAgentIsToldTheOwnersNameOnceItIsKnown(t *testing.T) {
	w := newWebWorld(t, &fakeGate{})
	require.NoError(t, w.store.SetSetting(t.Context(), OwnerNameSetting, "Sam", noon))
	w.start()
	job := w.limitedJob(store.NewJob{SafetyCheck: true, Web: true, Memory: true})
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, StandingInstructions+" The owner's name is Sam."+visualReplies+commandsOffInstruction+switchedOffInstruction, w.model.seen()[0].System)
}

func TestTheAgentGoesByTheNameItsOwnerChose(t *testing.T) {
	for own, told := range map[string]string{
		"":             strings.Replace(StandingInstructions, "You are Jammy,", "You are Marmalade,", 1),
		"Be cheerful.": "Be cheerful. Your name is Marmalade.",
	} {
		w := newWebWorld(t, &fakeGate{})
		require.NoError(t, w.store.SetSetting(t.Context(), AgentNameSetting, "Marmalade", noon))
		require.NoError(t, w.store.SetSetting(t.Context(), InstructionsSetting, own, noon))
		w.start()
		job := w.limitedJob(store.NewJob{SafetyCheck: true, Web: true})
		w.waitForStatus(job.ID, store.StatusDone)

		assert.True(t, strings.HasPrefix(w.model.seen()[0].System, told+visualReplies+commandsOffInstruction), w.model.seen()[0].System)
	}
}
