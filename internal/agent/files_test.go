package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

type fakeFiles struct {
	store   *store.Store
	refusal error
}

func (f *fakeFiles) Deliver(ctx context.Context, _ int64, file store.File) error {
	if f.refusal != nil {
		return f.refusal
	}
	return f.store.FileDelivered(ctx, file.ID, "saved "+file.Name)
}

func (w *world) addFile(id string) {
	w.t.Helper()
	require.NoError(w.t, w.store.AddFile(context.Background(), store.File{ID: id, Name: id + ".pdf", Size: 1234567}, noon))
}

func (w *world) jobWithFiles(text string, files ...string) store.Job {
	w.t.Helper()
	job, _, err := w.store.CreateJob(context.Background(), store.NewJob{Title: "files", Model: testModel, SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: store.NewMessage{Text: text, Files: files}}, noon)
	require.NoError(w.t, err)
	w.runner.Wake()
	return job
}

func TestTheAgentIsToldWhereAddedFilesAre(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply { return reply{text: "Read them."} })
	w.runner.files = &fakeFiles{store: w.store}
	w.addFile("one")
	w.addFile("two")
	w.addFile("alone")
	w.start()

	first := w.jobWithFiles("Read these", "one", "two")
	w.waitForStatus(first.ID, store.StatusDone)
	second := w.jobWithFiles("", "alone")
	w.waitForStatus(second.ID, store.StatusDone)

	requests := w.model.seen()
	require.Len(t, requests, 2)
	assert.Equal(t, "Read these\n\nFiles the owner added, in this job's own folder:\n- uploads/saved one.pdf (1,234,567 bytes)\n- uploads/saved two.pdf (1,234,567 bytes)", requests[0].Messages[0].Text)
	assert.Equal(t, "Files the owner added, in this job's own folder:\n- uploads/saved alone.pdf (1,234,567 bytes)", requests[1].Messages[0].Text)
}

func TestAFileThatCannotBeDeliveredStopsTheChatUntilTheOwnerWrites(t *testing.T) {
	w := newWorld(t, func(context.Context, int, llm.Request) reply { return reply{text: "Read it."} })
	files := &fakeFiles{store: w.store, refusal: errors.New("the disk is full")}
	w.runner.files = files
	w.addFile("one")
	w.start()

	job := w.jobWithFiles("Read this", "one")
	failed := w.waitForStatus(job.ID, store.StatusFailed)
	assert.Equal(t, "one.pdf could not be added to this chat: the disk is full", failed.StatusNote)
	assert.Empty(t, w.model.seen())

	w.stop()
	files.refusal = nil
	w.start()
	w.ownerSays(context.Background(), job.ID, "Try again")
	w.waitForStatus(job.ID, store.StatusDone)
	assert.Contains(t, w.model.seen()[0].Messages[0].Text, "uploads/saved one.pdf")
}

func TestAChangedModelIsUsedFromTheNextStep(t *testing.T) {
	var w *world
	w = newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		if call == 1 {
			return reply{calls: []llm.ToolCall{command("c1", "one")}}
		}
		return reply{text: "Finished"}
	}, commandTool(func(_ context.Context, jobID int64, _ json.RawMessage) (Result, error) {
		model := "groq/other"
		w.change(jobID, store.JobChange{Model: &model})
		return Result{Output: "finished"}, nil
	}))
	w.start()

	job := w.newJob("Do it")
	w.waitForStatus(job.ID, store.StatusDone)

	requests := w.model.seen()
	require.Len(t, requests, 2)
	assert.Equal(t, testModel, requests[0].Model)
	assert.Equal(t, "groq/other", requests[1].Model)
}
