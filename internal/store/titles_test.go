package store

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAChatIsTitledAgainOnlyWhenItHasSomethingNewAndIsNotWorking(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	job, message, err := s.CreateJob(ctx, NewJob{Title: "first line", Model: "openai/test", Message: NewMessage{Text: "first line"}}, noon)
	require.NoError(t, err)
	toTitle := func() []string {
		t.Helper()
		jobs, err := s.ListJobsToTitle(ctx)
		require.NoError(t, err)
		titles := []string{}
		for _, job := range jobs {
			titles = append(titles, job.Title)
		}
		return titles
	}

	assert.Empty(t, toTitle(), "queued")
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusRunning, noon))
	assert.Empty(t, toTitle(), "running")
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusWaiting, noon))
	assert.Equal(t, []string{"first line"}, toTitle())

	require.NoError(t, s.SetTitle(ctx, job.ID, "A better title", "", message.ID))
	assert.Empty(t, toTitle(), "nothing new")
	titled, _, err := s.FindJob(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, "A better title", titled.Title)
	assert.Equal(t, job.UpdatedAt, titled.UpdatedAt, "a new title is no news in the chat")

	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusRunning, noon))
	_, err = s.AddAgentMessage(ctx, job.ID, "More.", "[]", 1, 1, noon)
	require.NoError(t, err)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusDone, noon))
	assert.Equal(t, []string{"A better title"}, toTitle())
}
