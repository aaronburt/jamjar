package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runningJob(t *testing.T, s *Store, title string) Job {
	t.Helper()
	job := newJob(t, s, title)
	require.NoError(t, s.SetJobStatus(context.Background(), job.ID, StatusRunning, noon))
	return job
}

func found(t *testing.T, s *Store, id int64) Job {
	t.Helper()
	job, ok, err := s.FindJob(context.Background(), id)
	require.NoError(t, err)
	require.True(t, ok)
	return job
}

func count(n int) *int {
	return &n
}

func TestClaimQueuedJobStartsTheOldestQueuedJobAndClearsItsNote(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	later := noon.Add(time.Minute)
	done := newJob(t, s, "already done")
	require.NoError(t, s.SetJobStatus(ctx, done.ID, StatusDone, noon))
	first := newJob(t, s, "first")
	second := newJob(t, s, "second")
	_, err := s.db.Exec("UPDATE jobs SET status_note = 'an old note' WHERE id = ?", first.ID)
	require.NoError(t, err)

	claimed, ok, err := s.ClaimQueuedJob(ctx, later)

	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, first.ID, claimed.ID)
	assert.Equal(t, StatusRunning, claimed.Status)
	assert.Empty(t, claimed.StatusNote)
	assert.Equal(t, later, claimed.UpdatedAt)
	assert.Equal(t, claimed, found(t, s, first.ID))
	assert.Equal(t, StatusQueued, found(t, s, second.ID).Status)
	assert.Equal(t, StatusDone, found(t, s, done.ID).Status)
}

func TestClaimQueuedJobReportsWhenNothingIsQueued(t *testing.T) {
	s, _ := openTemp(t)
	runningJob(t, s, "busy")

	_, ok, err := s.ClaimQueuedJob(context.Background(), noon)

	require.NoError(t, err)
	assert.False(t, ok)
}

func TestRequeueRunningJobsQueuesOnlyJobsThatWereRunning(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	later := noon.Add(time.Minute)
	running := runningJob(t, s, "running")
	waiting := newJob(t, s, "waiting")
	require.NoError(t, s.SetJobStatus(ctx, waiting.ID, StatusWaiting, noon))

	requeued, err := s.RequeueRunningJobs(ctx, later)

	require.NoError(t, err)
	assert.Equal(t, int64(1), requeued)
	assert.Equal(t, StatusQueued, found(t, s, running.ID).Status)
	assert.Equal(t, later, found(t, s, running.ID).UpdatedAt)
	assert.Equal(t, StatusWaiting, found(t, s, waiting.ID).Status)
}

func TestAgentAndToolMessagesAreStoredWithTheirContentAndTokenCounts(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	later := noon.Add(time.Minute)
	job := runningJob(t, s, "one")

	agent, err := s.AddAgentMessage(ctx, job.ID, "I will check.", `{"text":"I will check.","tool_calls":[]}`, 120, 7, later)
	require.NoError(t, err)
	tool, err := s.AddToolMessage(ctx, job.ID, "1.2G /var", `{"tool_call_id":"c1","name":"run_command","output":"1.2G /var","is_error":false}`, later)
	require.NoError(t, err)

	assert.Equal(t, Message{ID: 2, JobID: job.ID, JobPublicID: job.PublicID, Role: RoleAgent, Text: "I will check.", Content: `{"text":"I will check.","tool_calls":[]}`, InputTokens: count(120), OutputTokens: count(7), CreatedAt: later}, agent)
	assert.Equal(t, Message{ID: 3, JobID: job.ID, JobPublicID: job.PublicID, Role: RoleTool, Text: "1.2G /var", Content: `{"tool_call_id":"c1","name":"run_command","output":"1.2G /var","is_error":false}`, CreatedAt: later}, tool)
	messages, err := s.JobMessages(ctx, job.ID)
	require.NoError(t, err)
	require.Len(t, messages, 3)
	assert.Equal(t, agent, messages[1])
	assert.Equal(t, tool, messages[2])
	assert.Nil(t, messages[0].InputTokens)
	assert.Equal(t, later, found(t, s, job.ID).UpdatedAt)
}

func TestAgentAndToolMessagesAreRefusedOnceAJobIsNoLongerRunning(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "one")
	_, _, err := s.StopJob(ctx, job.ID, noon)
	require.NoError(t, err)

	_, agentErr := s.AddAgentMessage(ctx, job.ID, "late", `{"text":"late","tool_calls":[]}`, 1, 1, noon)
	_, toolErr := s.AddToolMessage(ctx, job.ID, "late", `{}`, noon)

	assert.ErrorIs(t, agentErr, ErrJobNotRunning)
	assert.ErrorIs(t, toolErr, ErrJobNotRunning)
	messages, err := s.JobMessages(ctx, job.ID)
	require.NoError(t, err)
	assert.Len(t, messages, 1)
}

func TestEndRunSetsTheStatusAndNoteOfARunningJob(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	later := noon.Add(time.Minute)
	job := runningJob(t, s, "one")

	outcome, err := s.EndRun(ctx, job.ID, StatusFailed, "the provider said no", 1, later)

	require.NoError(t, err)
	assert.Equal(t, RunEnded, outcome)
	ended := found(t, s, job.ID)
	assert.Equal(t, StatusFailed, ended.Status)
	assert.Equal(t, "the provider said no", ended.StatusNote)
	assert.Equal(t, later, ended.UpdatedAt)
}

func TestEndRunLeavesAJobRunningWhenTheOwnerSpokeSinceTheLoopLastLooked(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "one")
	_, unseen, _, err := s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: "one more thing"}, noon)
	require.NoError(t, err)

	outcome, err := s.EndRun(ctx, job.ID, StatusDone, "", unseen.ID-1, noon)

	require.NoError(t, err)
	assert.Equal(t, OwnerSpoke, outcome)
	assert.Equal(t, StatusRunning, found(t, s, job.ID).Status)

	outcome, err = s.EndRun(ctx, job.ID, StatusDone, "", unseen.ID, noon)

	require.NoError(t, err)
	assert.Equal(t, RunEnded, outcome)
	assert.Equal(t, StatusDone, found(t, s, job.ID).Status)
}

func TestEndRunDoesNotTouchAJobThatIsNotRunning(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "one")
	_, _, err := s.StopJob(ctx, job.ID, noon)
	require.NoError(t, err)

	outcome, err := s.EndRun(ctx, job.ID, StatusDone, "", 1, noon)

	require.NoError(t, err)
	assert.Equal(t, NotRunning, outcome)
	assert.Equal(t, StatusStopped, found(t, s, job.ID).Status)
}

func TestAReplyOrAStopClearsAnOldStatusNote(t *testing.T) {
	for _, act := range []func(ctx context.Context, s *Store, id int64) error{
		func(ctx context.Context, s *Store, id int64) error {
			_, _, _, err := s.AddOwnerMessage(ctx, id, NewMessage{Text: "carry on"}, noon)
			return err
		},
		func(ctx context.Context, s *Store, id int64) error {
			_, _, err := s.StopJob(ctx, id, noon)
			return err
		},
	} {
		s, _ := openTemp(t)
		ctx := context.Background()
		job := runningJob(t, s, "one")
		_, err := s.EndRun(ctx, job.ID, StatusWaiting, "Paused after 50 model calls. Reply to continue.", 1, noon)
		require.NoError(t, err)

		require.NoError(t, act(ctx, s, job.ID))

		assert.Empty(t, found(t, s, job.ID).StatusNote)
	}
}

func TestWritersWorkingAtTheSameTimeWaitForEachOtherInsteadOfFailing(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	failures := make(chan error, 8)

	for writer := 0; writer < 8; writer++ {
		go func() {
			for step := 0; step < 25; step++ {
				job, _, err := s.CreateJob(ctx, NewJob{Title: "busy", Model: "openai/test-model", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: NewMessage{Text: "first message"}}, noon)
				if err == nil {
					_, _, _, err = s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: "and another thing"}, noon)
				}
				if err == nil {
					_, _, err = s.ClaimQueuedJob(ctx, noon)
				}
				if err != nil {
					failures <- err
					return
				}
			}
			failures <- nil
		}()
	}

	for writer := 0; writer < 8; writer++ {
		require.NoError(t, <-failures)
	}
}
