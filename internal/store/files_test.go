package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func addFile(t *testing.T, s *Store, id, name string, at time.Time) {
	t.Helper()
	require.NoError(t, s.AddFile(context.Background(), File{ID: id, Name: name, Size: 3}, at))
}

func TestFilesGoWithTheMessageTheyWereSentWith(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	addFile(t, s, "b", "second.pdf", noon)
	addFile(t, s, "a", "first.pdf", noon)
	job, first, err := s.CreateJob(ctx, NewJob{Title: "first.pdf", Model: "openai/test-model", Message: NewMessage{Files: []string{"a", "b"}}}, noon)
	require.NoError(t, err)
	wanted := []File{{ID: "a", Name: "first.pdf", Size: 3}, {ID: "b", Name: "second.pdf", Size: 3}}
	assert.Equal(t, wanted, first.Files)
	assert.False(t, job.SafetyCheck)

	require.NoError(t, s.FileDelivered(ctx, "b", "second-2.pdf"))
	messages, err := s.JobMessages(ctx, job.ID)
	require.NoError(t, err)
	wanted[1] = File{ID: "b", Name: "second-2.pdf", Size: 3, Delivered: true}
	assert.Equal(t, wanted, messages[0].Files)
	waiting, err := s.WaitingFiles(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"a": true}, waiting)
}

func TestAMessageWithAMissingFileIsNotSaved(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	addFile(t, s, "a", "first.pdf", noon)
	job, _, err := s.CreateJob(ctx, NewJob{Title: "one", Model: "openai/test-model", Message: NewMessage{Text: "one", Files: []string{"a"}}}, noon)
	require.NoError(t, err)

	_, _, _, err = s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: "again", Files: []string{"a"}}, noon)
	require.ErrorIs(t, err, ErrFileMissing)
	messages, err := s.JobMessages(ctx, job.ID)
	require.NoError(t, err)
	assert.Len(t, messages, 1)
}

func TestOnlyUnsentFilesAreDeleted(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	addFile(t, s, "sent", "sent.pdf", noon)
	addFile(t, s, "old", "old.pdf", noon)
	addFile(t, s, "new", "new.pdf", noon.Add(time.Hour))
	_, _, err := s.CreateJob(ctx, NewJob{Title: "one", Model: "openai/test-model", Message: NewMessage{Files: []string{"sent"}}}, noon)
	require.NoError(t, err)

	deleted, err := s.DeleteUnsentFile(ctx, "sent")
	require.NoError(t, err)
	assert.False(t, deleted)
	require.NoError(t, s.DeleteUnsentFilesBefore(ctx, noon.Add(time.Minute)))
	waiting, err := s.WaitingFiles(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"sent": true, "new": true}, waiting)
	deleted, err = s.DeleteUnsentFile(ctx, "new")
	require.NoError(t, err)
	assert.True(t, deleted)
}

func TestAChangeToAJobLeavesTheRestAlone(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	job, _, err := s.CreateJob(ctx, NewJob{Title: "one", Model: "openai/test-model", Thinking: "high", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: NewMessage{Text: "one"}}, noon)
	require.NoError(t, err)

	off, model := false, "groq/other"
	changed, found, err := s.ChangeJob(ctx, job.ID, JobChange{SafetyCheck: &off})
	require.NoError(t, err)
	require.True(t, found)
	job.SafetyCheck = false
	assert.Equal(t, job, changed)
	changed, _, err = s.ChangeJob(ctx, job.ID, JobChange{Model: &model})
	require.NoError(t, err)
	job.Model = model
	assert.Equal(t, job, changed)
	_, found, err = s.ChangeJob(ctx, 99, JobChange{Model: &model})
	require.NoError(t, err)
	assert.False(t, found)
}
