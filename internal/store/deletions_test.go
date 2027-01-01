package store

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestADeletedChatLeavesTheDatabaseAndItsNotesStay(t *testing.T) {
	ctx := context.Background()
	s, path := openTemp(t)
	addFile(t, s, "given", "given.pdf", noon)
	addFile(t, s, "waiting", "waiting.pdf", noon)
	job, first, err := s.CreateJob(ctx, NewJob{Title: "Plan the marigold trip", Model: "openai/test", Message: NewMessage{Text: "Plan the marigold trip", Files: []string{"given", "waiting"}}}, noon)
	require.NoError(t, err)
	require.NoError(t, s.FileDelivered(ctx, "given", "given.pdf"))
	_, err = s.AddCheck(ctx, Check{JobID: job.ID, MessageID: first.ID, CallID: "a", Server: "web", Tool: "web_search", Arguments: "{}", Verdict: "allowed"}, noon)
	require.NoError(t, err)
	other := newJob(t, s, "Another chat")
	require.NoError(t, s.AddNote(ctx, "Written by the owner.", noon))
	for _, text := range []string{"Likes trains.", "Has a cat."} {
		require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteAdd, Text: text}, noon))
	}
	require.NoError(t, s.AnswerNoteRequest(ctx, memoryOf(t, s).Waiting[0].ID, true, noon))

	waiting, found, err := s.DeleteJob(ctx, job.ID)

	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, []string{"waiting"}, waiting)
	_, found, err = s.FindJobByPublicID(ctx, job.PublicID)
	require.NoError(t, err)
	assert.False(t, found)
	for _, table := range []string{"messages", "checks", "files"} {
		var rows int
		require.NoError(t, s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&rows))
		assert.Equal(t, map[string]int{"messages": 1}[table], rows, table)
	}
	_, found, err = s.FindJob(ctx, other.ID)
	require.NoError(t, err)
	assert.True(t, found)

	memory := memoryOf(t, s)
	assert.Equal(t, []string{"Likes trains.", "Written by the owner."}, noteTexts(memory))
	assert.True(t, memory.Notes[0].ChatDeleted)
	assert.False(t, memory.Notes[1].ChatDeleted)
	require.Len(t, memory.Waiting, 1)
	assert.True(t, memory.Waiting[0].ChatDeleted)
	require.NoError(t, s.AnswerNoteRequest(ctx, memory.Waiting[0].ID, true, noon))
	kept := memoryOf(t, s).Notes[0]
	assert.Equal(t, "Has a cat.", kept.Text)
	assert.True(t, kept.ChatDeleted)

	require.NoError(t, s.Close())
	stored, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(stored), "marigold")
	assert.Contains(t, string(stored), "Likes trains.")
}

func TestADeletedChatsFolderIsRememberedUntilItIsRemoved(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	job := newJob(t, s, "one")
	_, found, err := s.DeleteJob(ctx, job.ID)
	require.NoError(t, err)
	require.True(t, found)

	folders, err := s.FoldersToRemove(ctx)
	require.NoError(t, err)
	assert.Equal(t, []int64{job.ID}, folders)
	require.NoError(t, s.FolderRemoved(ctx, job.ID))
	folders, err = s.FoldersToRemove(ctx)
	require.NoError(t, err)
	assert.Empty(t, folders)

	_, found, err = s.DeleteJob(ctx, job.ID)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Greater(t, newJob(t, s, "two").ID, job.ID)
}
