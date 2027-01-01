package store

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func agentSays(t *testing.T, s *Store, jobID int64, text string) Message {
	t.Helper()
	message, err := s.AddAgentMessage(context.Background(), jobID, text, `{"text":"`+text+`","tool_calls":[]}`, 1, 1, noon)
	require.NoError(t, err)
	return message
}

func answeredJob(t *testing.T, s *Store, text string) Job {
	t.Helper()
	job := runningJob(t, s, "a chat")
	agentSays(t, s, job.ID, text)
	require.NoError(t, s.SetJobStatus(context.Background(), job.ID, StatusDone, noon))
	return job
}

func texts(t *testing.T, s *Store, jobID int64) []string {
	t.Helper()
	messages, err := s.JobMessages(context.Background(), jobID)
	require.NoError(t, err)
	said := []string{}
	for _, message := range messages {
		said = append(said, message.Text)
	}
	return said
}

func replies(t *testing.T, s *Store, jobID int64) []Reply {
	t.Helper()
	read, err := s.JobReplies(context.Background(), jobID)
	require.NoError(t, err)
	return read
}

func regenerate(t *testing.T, s *Store, jobID int64, text string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	_, err := s.RegenerateReply(ctx, jobID, at)
	require.NoError(t, err)
	require.NoError(t, s.SetJobStatus(ctx, jobID, StatusRunning, at))
	if text != "" {
		agentSays(t, s, jobID, text)
	}
}

func TestRegeneratingSetsTheLatestReplyAsideAndQueuesTheJob(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	later := noon.Add(time.Hour)
	job := answeredJob(t, s, "first try")
	assert.Empty(t, replies(t, s, job.ID))

	queued, err := s.RegenerateReply(ctx, job.ID, later)

	require.NoError(t, err)
	assert.Equal(t, StatusQueued, queued.Status)
	assert.Equal(t, later, queued.UpdatedAt)
	assert.Equal(t, []string{"first message"}, texts(t, s, job.ID))
	assert.Equal(t, []Reply{{MessageID: 1, Place: 2, Count: 2, StartedAt: later}}, replies(t, s, job.ID))
}

func TestAnEarlierReplyComesBackWithItsStatusAndTheOtherIsKept(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := answeredJob(t, s, "first try")
	regenerate(t, s, job.ID, "second try", noon.Add(time.Hour))
	_, err := s.EndRun(ctx, job.ID, StatusFailed, "cut off", 99, noon)
	require.NoError(t, err)

	shown, err := s.ShowReply(ctx, job.ID, 1, 1)

	require.NoError(t, err)
	assert.Equal(t, StatusDone, shown.Status)
	assert.Empty(t, shown.StatusNote)
	assert.Equal(t, []string{"first message", "first try"}, texts(t, s, job.ID))
	assert.Equal(t, []Reply{{MessageID: 1, Place: 1, Count: 2, StartedAt: noon}}, replies(t, s, job.ID))

	shown, err = s.ShowReply(ctx, job.ID, 1, 2)

	require.NoError(t, err)
	assert.Equal(t, StatusFailed, shown.Status)
	assert.Equal(t, "cut off", shown.StatusNote)
	assert.Equal(t, []string{"first message", "second try"}, texts(t, s, job.ID))
}

func TestAThirdReplyTakesTheNextPlaceWhicheverWasShowing(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := answeredJob(t, s, "first try")
	regenerate(t, s, job.ID, "second try", noon)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusDone, noon))
	_, err := s.ShowReply(ctx, job.ID, 1, 1)
	require.NoError(t, err)

	regenerate(t, s, job.ID, "third try", noon)

	assert.Equal(t, []string{"first message", "third try"}, texts(t, s, job.ID))
	assert.Equal(t, 3, replies(t, s, job.ID)[0].Place)
	assert.Equal(t, 3, replies(t, s, job.ID)[0].Count)
}

func TestAReplyThatNeverCameIsNotKept(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "a chat")
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusFailed, noon))

	regenerate(t, s, job.ID, "", noon.Add(time.Minute))
	assert.Equal(t, []Reply{{MessageID: 1, Place: 1, Count: 1, StartedAt: noon.Add(time.Minute)}}, replies(t, s, job.ID))
	agentSays(t, s, job.ID, "first try")
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusDone, noon))
	regenerate(t, s, job.ID, "", noon)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusFailed, noon))
	regenerate(t, s, job.ID, "", noon)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusFailed, noon))
	assert.Equal(t, 2, replies(t, s, job.ID)[0].Count)

	_, err := s.ShowReply(ctx, job.ID, 1, 1)

	require.NoError(t, err)
	assert.Equal(t, []Reply{{MessageID: 1, Place: 1, Count: 1, StartedAt: noon.Add(time.Minute)}}, replies(t, s, job.ID))
	assert.Equal(t, []string{"first message", "first try"}, texts(t, s, job.ID))
}

func TestOnlyTheReplyToTheLastMessageIsSetAside(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "a chat")
	agentSays(t, s, job.ID, "step one")
	_, _, _, err := s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: "second message"}, noon)
	require.NoError(t, err)
	_, err = s.AddToolMessage(ctx, job.ID, "not run", "{}", noon)
	require.NoError(t, err)
	agentSays(t, s, job.ID, "first try")
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusDone, noon))

	regenerate(t, s, job.ID, "second try", noon)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusDone, noon))

	assert.Equal(t, []string{"first message", "step one", "second message", "not run", "second try"}, texts(t, s, job.ID))
	assert.Equal(t, int64(3), replies(t, s, job.ID)[0].MessageID)
}

func TestAnEarlierTurnsReplyCanBeSwitchedWithoutTouchingTheRest(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := answeredJob(t, s, "first try")
	regenerate(t, s, job.ID, "second try", noon)
	_, _, _, err := s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: "go on"}, noon)
	require.NoError(t, err)
	_, err = s.AddToolMessage(ctx, job.ID, "not run", "{}", noon)
	require.NoError(t, err)
	agentSays(t, s, job.ID, "went on")
	_, err = s.EndRun(ctx, job.ID, StatusFailed, "cut off", 99, noon)
	require.NoError(t, err)

	shown, err := s.ShowReply(ctx, job.ID, 1, 1)

	require.NoError(t, err)
	assert.Equal(t, StatusFailed, shown.Status)
	assert.Equal(t, "cut off", shown.StatusNote)
	assert.Equal(t, []string{"first message", "first try", "go on", "went on"}, texts(t, s, job.ID))
	_, err = s.ShowReply(ctx, job.ID, 1, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"first message", "second try", "go on", "not run", "went on"}, texts(t, s, job.ID))
}

func TestABusyJobRefusesToChangeItsReplies(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := answeredJob(t, s, "first try")
	regenerate(t, s, job.ID, "second try", noon)

	for _, status := range []string{StatusQueued, StatusRunning} {
		require.NoError(t, s.SetJobStatus(ctx, job.ID, status, noon))
		_, err := s.RegenerateReply(ctx, job.ID, noon)
		assert.ErrorIs(t, err, ErrJobBusy, status)
		_, err = s.ShowReply(ctx, job.ID, 1, 1)
		assert.ErrorIs(t, err, ErrJobBusy, status)
	}

	messages, err := s.JobMessages(ctx, job.ID)
	require.NoError(t, err)
	_, err = s.AddCheck(ctx, Check{JobID: job.ID, MessageID: messages[1].ID, CallID: "c", Arguments: "{}", Verdict: VerdictRefused, Pending: true}, noon)
	require.NoError(t, err)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusWaiting, noon))
	_, err = s.RegenerateReply(ctx, job.ID, noon)
	assert.ErrorIs(t, err, ErrJobBusy)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusStopped, noon))
	regenerate(t, s, job.ID, "third try", noon)
	require.NoError(t, s.SetJobStatus(ctx, job.ID, StatusWaiting, noon))
	_, err = s.RegenerateReply(ctx, job.ID, noon)
	assert.NoError(t, err)
}

func TestAReplyThatIsNotThereCannotBeShown(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := answeredJob(t, s, "first try")
	other := answeredJob(t, s, "elsewhere")
	regenerate(t, s, other.ID, "elsewhere again", noon)
	require.NoError(t, s.SetJobStatus(ctx, other.ID, StatusDone, noon))

	_, err := s.ShowReply(ctx, job.ID, 1, 2)
	assert.ErrorIs(t, err, ErrReplyMissing)
	_, err = s.ShowReply(ctx, job.ID, replies(t, s, other.ID)[0].MessageID, 1)
	assert.ErrorIs(t, err, ErrReplyMissing)
	_, err = s.RegenerateReply(ctx, 99, noon)
	assert.ErrorIs(t, err, ErrJobMissing)
}

func TestAReplySetAsideIsNeitherFoundNorCheckedAndLeavesWithItsJob(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := answeredJob(t, s, "marmalade")
	messages, err := s.JobMessages(ctx, job.ID)
	require.NoError(t, err)
	_, err = s.AddCheck(ctx, Check{JobID: job.ID, MessageID: messages[1].ID, CallID: "c", Arguments: "{}", Verdict: VerdictRefused}, noon)
	require.NoError(t, err)
	regenerate(t, s, job.ID, "chutney", noon)

	found, err := s.Search(ctx, "marmalade", 10)
	require.NoError(t, err)
	assert.Empty(t, found)
	checks, err := s.JobChecks(ctx, job.ID)
	require.NoError(t, err)
	assert.Empty(t, checks)

	_, err = s.db.Exec("DELETE FROM jobs WHERE id = ?", job.ID)
	require.NoError(t, err)
	var left int
	require.NoError(t, s.db.QueryRow("SELECT (SELECT COUNT(*) FROM messages) + (SELECT COUNT(*) FROM replies)").Scan(&left))
	assert.Zero(t, left)
}
