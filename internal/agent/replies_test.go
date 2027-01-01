package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

func TestARegeneratedReplyDoesTheWorkAgainWithoutSeeingTheFirst(t *testing.T) {
	w := newWorld(t, func(_ context.Context, call int, _ llm.Request) reply {
		switch call {
		case 1, 3:
			return reply{calls: []llm.ToolCall{command("c", "ls")}}
		case 2:
			return reply{text: "Plum."}
		}
		return reply{text: "Quince."}
	}, echoTool())
	w.start()
	job := w.newJob("Name a jam")
	w.waitForStatus(job.ID, store.StatusDone)

	_, err := w.store.RegenerateReply(t.Context(), job.ID, noon)
	require.NoError(t, err)
	w.runner.Wake()

	w.waitForStatus(job.ID, store.StatusDone)
	requests := w.model.seen()
	require.Len(t, requests, 4)
	assert.Equal(t, requests[0].Messages, requests[2].Messages)
	assert.Equal(t, requests[1].Messages, requests[3].Messages)
	messages := w.messages(job.ID)
	assert.Equal(t, "Quince.", messages[len(messages)-1].Text)
	assert.Len(t, messages, 4)
}
