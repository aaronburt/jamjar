package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newJob(t *testing.T, s *Store, title string) Job {
	t.Helper()
	job, _, err := s.CreateJob(context.Background(), title, "openai/test-model", "first message", noon)
	require.NoError(t, err)
	return job
}

func TestCreateJobStoresAQueuedJobWithItsFirstOwnerMessage(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	job, message, err := s.CreateJob(ctx, "Sort the photos", "openai/test-model", "Sort the photos\nby year", noon)

	require.NoError(t, err)
	assert.Equal(t, Job{ID: 1, Title: "Sort the photos", Status: StatusQueued, Model: "openai/test-model", CreatedAt: noon, UpdatedAt: noon}, job)
	assert.Equal(t, Message{ID: 1, JobID: 1, Role: RoleOwner, Text: "Sort the photos\nby year", Content: `{"text":"Sort the photos\nby year"}`, CreatedAt: noon}, message)
	found, ok, err := s.FindJob(ctx, 1)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, job, found)
	messages, err := s.JobMessages(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, []Message{message}, messages)
}

func TestJobIDsCountUpAndAreNeverReused(t *testing.T) {
	s, _ := openTemp(t)
	first := newJob(t, s, "one")
	second := newJob(t, s, "two")
	_, err := s.db.Exec("DELETE FROM jobs WHERE id = ?", second.ID)
	require.NoError(t, err)

	third := newJob(t, s, "three")

	assert.Equal(t, int64(1), first.ID)
	assert.Equal(t, int64(2), second.ID)
	assert.Equal(t, int64(3), third.ID)
}

func TestDeletingAJobDeletesItsMessages(t *testing.T) {
	s, _ := openTemp(t)
	job := newJob(t, s, "one")

	_, err := s.db.Exec("DELETE FROM jobs WHERE id = ?", job.ID)
	require.NoError(t, err)

	var messages int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM messages").Scan(&messages))
	assert.Equal(t, 0, messages)
}

func TestFindJobReportsAMissingJob(t *testing.T) {
	s, _ := openTemp(t)

	_, ok, err := s.FindJob(context.Background(), 7)

	require.NoError(t, err)
	assert.False(t, ok)
}

func TestListJobsIsNewestFirstInPages(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	for _, title := range []string{"one", "two", "three", "four", "five"} {
		newJob(t, s, title)
	}

	firstPage, err := s.ListJobs(ctx, 0, 2)
	require.NoError(t, err)
	secondPage, err := s.ListJobs(ctx, firstPage[1].ID, 2)
	require.NoError(t, err)

	assert.Equal(t, []int64{5, 4}, []int64{firstPage[0].ID, firstPage[1].ID})
	assert.Equal(t, []int64{3, 2}, []int64{secondPage[0].ID, secondPage[1].ID})
}

func TestAddOwnerMessageQueuesAJobThatWasNotMoving(t *testing.T) {
	later := noon.Add(time.Hour)
	for before, after := range map[string]string{
		StatusQueued:  StatusQueued,
		StatusRunning: StatusRunning,
		StatusWaiting: StatusQueued,
		StatusDone:    StatusQueued,
		StatusFailed:  StatusQueued,
		StatusStopped: StatusQueued,
	} {
		s, _ := openTemp(t)
		ctx := context.Background()
		job := newJob(t, s, "one")
		require.NoError(t, s.SetJobStatus(ctx, job.ID, before, noon))

		updated, message, found, err := s.AddOwnerMessage(ctx, job.ID, "and another thing", later)

		require.NoError(t, err, before)
		assert.True(t, found, before)
		assert.Equal(t, after, updated.Status, before)
		assert.Equal(t, later, updated.UpdatedAt, before)
		assert.Equal(t, Message{ID: 2, JobID: job.ID, Role: RoleOwner, Text: "and another thing", Content: `{"text":"and another thing"}`, CreatedAt: later}, message, before)
	}
}

func TestAddOwnerMessageReportsAMissingJobAndStoresNothing(t *testing.T) {
	s, _ := openTemp(t)

	_, _, found, err := s.AddOwnerMessage(context.Background(), 7, "hello", noon)

	require.NoError(t, err)
	assert.False(t, found)
	var messages int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM messages").Scan(&messages))
	assert.Equal(t, 0, messages)
}

func TestStopJobStopsOnlyAJobThatHasNotEnded(t *testing.T) {
	later := noon.Add(time.Hour)
	for before, wanted := range map[string]StopOutcome{
		StatusQueued:  Stopped,
		StatusRunning: Stopped,
		StatusWaiting: Stopped,
		StatusDone:    AlreadyEnded,
		StatusFailed:  AlreadyEnded,
		StatusStopped: AlreadyEnded,
	} {
		s, _ := openTemp(t)
		ctx := context.Background()
		job := newJob(t, s, "one")
		require.NoError(t, s.SetJobStatus(ctx, job.ID, before, noon))

		updated, outcome, err := s.StopJob(ctx, job.ID, later)

		require.NoError(t, err, before)
		assert.Equal(t, wanted, outcome, before)
		if wanted == Stopped {
			assert.Equal(t, StatusStopped, updated.Status, before)
			assert.Equal(t, later, updated.UpdatedAt, before)
		}
		found, _, err := s.FindJob(ctx, job.ID)
		require.NoError(t, err)
		if wanted == AlreadyEnded {
			assert.Equal(t, before, found.Status, before)
		}
	}
}

func TestStopJobReportsAMissingJob(t *testing.T) {
	s, _ := openTemp(t)

	_, outcome, err := s.StopJob(context.Background(), 7, noon)

	require.NoError(t, err)
	assert.Equal(t, JobMissing, outcome)
}

func TestSetJobStatusRefusesAnUnknownStatus(t *testing.T) {
	s, _ := openTemp(t)
	job := newJob(t, s, "one")

	err := s.SetJobStatus(context.Background(), job.ID, "paused", noon)

	require.Error(t, err)
}
