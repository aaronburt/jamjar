package agent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

func suggestion(arguments string) llm.ToolCall {
	return llm.ToolCall{ID: "n1", Name: SuggestNote, Arguments: arguments}
}

func newNotesWorld(t *testing.T, arguments string) *world {
	t.Helper()
	w := newWorld(t, func(_ context.Context, _ int, request llm.Request) reply {
		if arguments != "" && request.Messages[len(request.Messages)-1].Role == llm.RoleUser {
			return reply{calls: []llm.ToolCall{suggestion(arguments)}}
		}
		return reply{text: "Done."}
	})
	w.runner.tools = []Tool{SuggestNoteTool(w.store, w.live, func() time.Time { return noon })}
	return w
}

func (w *world) memory() store.Memory {
	w.t.Helper()
	memory, err := w.store.Memory(context.Background())
	require.NoError(w.t, err)
	return memory
}

func TestASuggestedNoteWaitsForTheOwnerWhileTheChatCarriesOn(t *testing.T) {
	w := newNotesWorld(t, `{"action":"add","text":"No early trains."}`)
	w.start()
	job := w.newJob("Find a train")
	w.waitForStatus(job.ID, store.StatusDone)

	memory := w.memory()
	assert.Empty(t, memory.Notes)
	require.Len(t, memory.Waiting, 1)
	assert.Equal(t, "No early trains.", memory.Waiting[0].Text)
	assert.Equal(t, job.PublicID, memory.Waiting[0].JobPublicID)
	assert.Equal(t, []string{noteAskedResult}, w.results(job.ID))

	assert.Equal(t, StandingInstructions+visualReplies, w.model.seen()[1].System)
	require.NoError(t, w.store.AnswerNoteRequest(context.Background(), memory.Waiting[0].ID, true, noon))
	require.NoError(t, w.store.AddNote(context.Background(), "Prefers pounds.", noon))
	other := w.newJob("Something else")
	w.waitForStatus(other.ID, store.StatusDone)
	assert.Equal(t, StandingInstructions+visualReplies+"\n\nNotes from the owner's memory, each approved by the owner:\n- [1] No early trains.\n- [2] Prefers pounds.", w.model.seen()[2].System)
}

func TestABadSuggestionGoesBackToTheModelWithItsReason(t *testing.T) {
	for name, kind := range map[string]struct{ arguments, result string }{
		"no action":    {`{"text":"x"}`, noteArguments},
		"no text":      {`{"action":"add"}`, noteArguments},
		"unknown note": {`{"action":"remove","note":9}`, noteMissingResult},
		"known note":   {`{"action":"add","text":"Prefers pounds."}`, noteKnownResult},
	} {
		t.Run(name, func(t *testing.T) {
			w := newNotesWorld(t, kind.arguments)
			require.NoError(t, w.store.AddNote(context.Background(), "Prefers pounds.", noon))
			w.start()
			job := w.newJob("Do it")
			w.waitForStatus(job.ID, store.StatusDone)

			assert.Equal(t, []string{kind.result}, w.results(job.ID))
			assert.Empty(t, w.memory().Waiting)
		})
	}
}

func TestAChatWithMemoryOffNeitherSeesNorSuggestsNotes(t *testing.T) {
	w := newNotesWorld(t, `{"action":"add","text":"No early trains."}`)
	require.NoError(t, w.store.AddNote(context.Background(), "Prefers pounds.", noon))
	w.start()
	job := w.limitedJob(store.NewJob{SafetyCheck: true, Web: true, Commands: true})
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, StandingInstructions+visualReplies+memoryOffInstruction+switchedOffInstruction, w.model.seen()[0].System)
	assert.Empty(t, w.model.seen()[0].Tools)
	assert.Equal(t, []string{memoryOffResult}, w.results(job.ID))
	assert.Empty(t, w.memory().Waiting)
}

func TestTheOwnersInstructionsTakeThePlaceOfTheStandingOnes(t *testing.T) {
	w := newNotesWorld(t, "")
	w.start()
	job := w.newJob("one")
	w.waitForStatus(job.ID, store.StatusDone)
	require.NoError(t, w.store.SetSetting(context.Background(), InstructionsSetting, "Answer in French.", noon))

	_, _, _, err := w.store.AddOwnerMessage(context.Background(), job.ID, store.NewMessage{Text: "two"}, noon)
	require.NoError(t, err)
	w.runner.Wake()
	require.Eventually(t, func() bool { return len(w.model.seen()) == 2 }, 5*time.Second, 5*time.Millisecond)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, StandingInstructions+visualReplies, w.model.seen()[0].System)
	assert.Equal(t, "Answer in French. Your name is Jammy."+visualReplies, w.model.seen()[1].System)
}
