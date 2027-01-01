package agent

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

func (w *world) ownerSays(ctx context.Context, jobID int64, text string) {
	_, _, _, err := w.store.AddOwnerMessage(ctx, jobID, store.NewMessage{Text: text}, noon)
	assert.NoError(w.t, err)
	w.runner.Wake()
}

func TestAMessageToAWorkingJobDropsTheStepsAfterTheRunningOne(t *testing.T) {
	var w *world
	ran := 0
	w = newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{calls: []llm.ToolCall{command("c1", "one"), command("c2", "two"), command("c3", "three")}}
		}
		return reply{text: "Changed course."}
	}, commandTool(func(ctx context.Context, jobID int64, _ json.RawMessage) (Result, error) {
		ran++
		w.ownerSays(ctx, jobID, "Do something else")
		return Result{Output: "finished"}, nil
	}))
	w.start()

	job := w.newJob("Do it")

	w.waitForStatus(job.ID, store.StatusDone)
	assert.Equal(t, 1, ran)
	assert.Equal(t, []string{"finished", skippedResult, skippedResult}, w.results(job.ID))
	requests := w.model.seen()
	require.Len(t, requests, 2)
	last := requests[1].Messages
	assert.Equal(t, llm.Message{Role: llm.RoleUser, Text: "Do something else"}, last[len(last)-1])
	assert.Contains(t, w.messages(job.ID)[4].Content, `"skipped":true`)
}

func TestAMessageSentWhileTheAgentPlansDropsThatPlan(t *testing.T) {
	var w *world
	w = newWorld(t, func(ctx context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			w.ownerSays(ctx, 1, "Wait, not that")
			return reply{calls: []llm.ToolCall{command("c1", "rm photos")}}
		}
		return reply{text: "Left alone."}
	}, echoTool())
	w.start()

	job := w.newJob("Tidy up")

	w.waitForStatus(job.ID, store.StatusDone)
	assert.Equal(t, []string{skippedResult}, w.results(job.ID))
}

func TestAQuestionMakesTheJobWaitAndTheReplyAnswersIt(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{text: "I found two folders.", calls: []llm.ToolCall{
				{ID: "q", Name: AskOwner, Arguments: `{"question":"Which one holds the photos?"}`},
				command("c", "ls"),
			}}
		}
		return reply{text: "Thanks."}
	}, echoTool(), AskOwnerTool())
	w.start()

	job := w.newJob("Sort the photos")

	waiting := w.waitForStatus(job.ID, store.StatusWaiting)
	assert.Empty(t, waiting.StatusNote)
	assert.Equal(t, "I found two folders.\n\nWhich one holds the photos?", w.messages(job.ID)[1].Text)
	assert.Equal(t, []string{askedResult, waitingResult}, w.results(job.ID))

	w.ownerSays(t.Context(), job.ID, "The second")

	w.waitForStatus(job.ID, store.StatusDone)
	last := w.model.seen()[1].Messages
	assert.Equal(t, llm.Message{Role: llm.RoleUser, Text: "The second"}, last[len(last)-1])
}

func TestAnEmptyQuestionIsSentBackToTheAgent(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{calls: []llm.ToolCall{{ID: "q", Name: AskOwner, Arguments: `{"question":" "}`}}}
		}
		return reply{text: "Done."}
	}, AskOwnerTool())
	w.start()

	job := w.newJob("Do it")

	w.waitForStatus(job.ID, store.StatusDone)
	assert.Equal(t, []string{missingQuestionResult}, w.results(job.ID))
}

func TestTheAskOwnerToolIsDescribedInTheApprovedWords(t *testing.T) {
	assert.Equal(t, "Ask the owner a question and wait for the reply. Use it only when you cannot go on without an answer.", AskOwnerTool().Description)
}

func TestRaisingTheLimitStartsAQueuedJobAndLoweringItLetsJobsFinish(t *testing.T) {
	release := make(chan struct{})
	w := newWorld(t, func(ctx context.Context, _ int, _ llm.Request) reply {
		select {
		case <-release:
		case <-ctx.Done():
		}
		return reply{text: "Done."}
	})
	require.NoError(t, w.store.SetSetting(t.Context(), JobsAtOnce.Setting, "1", noon))
	first, second, third := w.newJob("one"), w.newJob("two"), w.newJob("three")
	w.start()
	w.waitForStatus(first.ID, store.StatusRunning)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, store.StatusQueued, w.job(second.ID).Status)

	require.NoError(t, w.store.SetSetting(t.Context(), JobsAtOnce.Setting, "2", noon))
	w.runner.Wake()
	w.waitForStatus(second.ID, store.StatusRunning)

	require.NoError(t, w.store.SetSetting(t.Context(), JobsAtOnce.Setting, "1", noon))
	w.runner.Wake()
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, store.StatusRunning, w.job(first.ID).Status)
	assert.Equal(t, store.StatusQueued, w.job(third.ID).Status)

	close(release)
	w.waitForStatus(third.ID, store.StatusDone)
}

func TestARunPausesAfterTheNumberOfCallsInSettings(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply {
		return reply{calls: []llm.ToolCall{command("c", "ls")}}
	}, echoTool())
	require.NoError(t, w.store.SetSetting(t.Context(), PauseAfter.Setting, "10", noon))
	w.start()

	job := w.newJob("Loop")

	assert.Equal(t, "Paused after 10 model calls. Reply to continue.", w.waitForStatus(job.ID, store.StatusWaiting).StatusNote)
	assert.Len(t, w.model.seen(), 10)
}
