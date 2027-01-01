package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheMostRecentlyActiveChatsAreSummarisedFirst(t *testing.T) {
	ctx := context.Background()
	s, _ := openTemp(t)
	start := func(title string) Job {
		t.Helper()
		job, _, err := s.CreateJob(ctx, NewJob{Title: title, Model: "openai/test", Message: NewMessage{Text: title}}, noon)
		require.NoError(t, err)
		return job
	}
	first := start("first")
	start("second")
	third := start("third")
	require.NoError(t, s.SetTitle(ctx, first.ID, "First", "It was first.", 1))
	require.NoError(t, s.SetTitle(ctx, first.ID, "First again", "", 1))
	require.NoError(t, s.SetJobStatus(ctx, third.ID, StatusWaiting, noon.Add(time.Minute)))
	require.NoError(t, s.SetJobStatus(ctx, first.ID, StatusDone, noon.Add(time.Hour)))

	recent, err := s.RecentJobSummaries(ctx, 2)

	require.NoError(t, err)
	assert.Equal(t, []JobSummary{
		{JobID: first.ID, Title: "First again", Summary: "It was first.", Status: StatusDone},
		{JobID: third.ID, Title: "third", Status: StatusWaiting},
	}, recent)
}
