package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func askedCheck(t *testing.T, s *Store, job Job, callID string) Check {
	t.Helper()
	ctx := context.Background()
	message, err := s.AddAgentMessage(ctx, job.ID, "", `{"tool_calls":[]}`, 1, 1, noon)
	require.NoError(t, err)
	check, err := s.AddCheck(ctx, Check{
		JobID: job.ID, MessageID: message.ID, CallID: callID, Server: "web", Tool: "web_search",
		Arguments: `{"words":"shoes"}`, Reason: "Find shoes", Verdict: VerdictRefused, Note: "Search for the weather.", Pending: true,
	}, noon)
	require.NoError(t, err)
	return check
}

func TestAChecksWholeRecordIsReadBack(t *testing.T) {
	s, _ := openTemp(t)
	job := runningJob(t, s, "weather")
	check := askedCheck(t, s, job, "c1")
	runningJob(t, s, "another")

	checks, err := s.JobChecks(context.Background(), job.ID)

	require.NoError(t, err)
	assert.Equal(t, []Check{{
		ID: 1, JobID: job.ID, JobPublicID: job.PublicID, MessageID: check.MessageID, CallID: "c1", Server: "web", Tool: "web_search",
		Arguments: `{"words":"shoes"}`, Reason: "Find shoes", Verdict: VerdictRefused, Note: "Search for the weather.", Pending: true, CreatedAt: noon,
	}}, checks)
}

func TestAnsweringAWaitingCheckQueuesItsJobOnce(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	later := noon.Add(time.Minute)
	job := runningJob(t, s, "weather")
	check := askedCheck(t, s, job, "c1")
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusWaiting, noon))

	queued, answered, err := s.AnswerCheck(ctx, job.ID, check.ID, AnswerAllowed, later)

	require.NoError(t, err)
	assert.Equal(t, StatusQueued, queued.Status)
	assert.Equal(t, later, queued.UpdatedAt)
	assert.Equal(t, AnswerAllowed, answered.Answer)
	assert.False(t, answered.Pending)
	assert.False(t, answered.Started)
	_, _, err = s.AnswerCheck(ctx, job.ID, check.ID, AnswerDenied, later)
	assert.ErrorIs(t, err, ErrCheckNotWaiting)
}

func TestACheckIsOnlyAnsweredThroughItsOwnWaitingJob(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "weather")
	check := askedCheck(t, s, job, "c1")
	other := newJob(t, s, "another")
	require.NoError(t, s.SetJobStatus(ctx, other.ID, StatusWaiting, noon))

	_, _, err := s.AnswerCheck(ctx, other.ID, check.ID, AnswerAllowed, noon)
	assert.ErrorIs(t, err, ErrCheckNotWaiting)
	_, _, err = s.AnswerCheck(ctx, job.ID, check.ID, AnswerAllowed, noon)
	assert.ErrorIs(t, err, ErrCheckNotWaiting, "a job that is not waiting")
	assert.Equal(t, StatusWaiting, found(t, s, other.ID).Status)
}

func TestWritingToAJobDeniesItsWaitingCheck(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "weather")
	askedCheck(t, s, job, "c1")
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusWaiting, noon))

	_, _, _, err := s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: "Never mind the shoes"}, noon)

	require.NoError(t, err)
	checks, err := s.JobChecks(ctx, job.ID)
	require.NoError(t, err)
	assert.Equal(t, AnswerDenied, checks[0].Answer)
	assert.False(t, checks[0].Pending)
}
