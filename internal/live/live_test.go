package live

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/store"
)

type fakeJobs struct {
	jobs map[int64]store.Job
	err  error
}

func (f *fakeJobs) FindJob(ctx context.Context, id int64) (store.Job, bool, error) {
	if ctx.Err() != nil {
		return store.Job{}, false, ctx.Err()
	}
	job, found := f.jobs[id]
	return job, found, f.err
}

func newHub(jobs ...store.Job) (*Hub, *fakeJobs) {
	found := &fakeJobs{jobs: map[int64]store.Job{}}
	for _, job := range jobs {
		found.jobs[job.ID] = job
	}
	return NewHub(found, slog.New(slog.NewJSONHandler(io.Discard, nil))), found
}

type joined struct {
	*Page
	cut atomic.Bool
}

func join(hub *Hub) *joined {
	page := &joined{}
	page.Page = hub.Join(func() { page.cut.Store(true) })
	return page
}

func (p *joined) received() []Event {
	events := []Event{}
	for {
		select {
		case event := <-p.Events:
			events = append(events, event)
		default:
			return events
		}
	}
}

func text(jobPublicID string, source, piece string, start bool) Event {
	return Event{Text: &Text{JobPublicID: jobPublicID, Source: source, Text: piece, Start: start}}
}

func TestEveryPageReceivesAJobAsItIsNow(t *testing.T) {
	hub, jobs := newHub(store.Job{ID: 7, Status: store.StatusQueued})
	first, second := join(hub), join(hub)
	jobs.jobs[7] = store.Job{ID: 7, Status: store.StatusRunning}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()

	hub.JobChanged(stopped, 7)

	wanted := []Event{{Job: &store.Job{ID: 7, Status: store.StatusRunning}}}
	assert.Equal(t, wanted, first.received())
	assert.Equal(t, wanted, second.received())
}

func TestAPageThatLeftReceivesNothing(t *testing.T) {
	hub, _ := newHub(store.Job{ID: 7})
	page := join(hub)
	hub.Leave(page.Page)

	hub.JobChanged(context.Background(), 7)

	assert.Empty(t, page.received())
	assert.False(t, page.cut.Load())
}

func TestTextArrivesPieceByPieceAndTheFirstPieceIsMarked(t *testing.T) {
	hub, _ := newHub()
	page := join(hub)
	run := hub.Follow(store.Job{ID: 7, PublicID: "chat-7"})

	run.Begin(SourceReply)
	run.Write("Let me ")
	run.Write("")
	run.Write("look.")
	run.Begin(SourceCommand)
	run.Write("a.txt\n")

	assert.Equal(t, []Event{
		text("chat-7", SourceReply, "Let me ", true),
		text("chat-7", SourceReply, "look.", false),
		text("chat-7", SourceCommand, "a.txt\n", true),
	}, page.received())
}

func TestAPageThatJoinsMidwayGetsTheUnfinishedTextOfEveryRunningJob(t *testing.T) {
	hub, _ := newHub()
	second, first, quiet := hub.Follow(store.Job{ID: 9, PublicID: "chat-9"}), hub.Follow(store.Job{ID: 7, PublicID: "chat-7"}), hub.Follow(store.Job{ID: 8, PublicID: "chat-8"})
	first.Begin(SourceReply)
	first.Write("Let me ")
	first.Write("look.")
	second.Begin(SourceCommand)
	second.Write("a.txt\n")
	quiet.Begin(SourceReply)

	page := join(hub)
	first.Write(" Done.")

	assert.Equal(t, []Event{
		text("chat-7", SourceReply, "Let me look.", true),
		text("chat-9", SourceCommand, "a.txt\n", true),
		text("chat-7", SourceReply, " Done.", false),
	}, page.received())
}

func TestASavedReplyOrResultReplacesTheLiveTextButAnOwnersMessageDoesNot(t *testing.T) {
	hub, _ := newHub()
	run := hub.Follow(store.Job{ID: 7, PublicID: "chat-7"})
	run.Begin(SourceReply)
	run.Write("Let me look.")

	hub.MessageSaved(store.Message{ID: 2, JobID: 7, Role: store.RoleOwner})
	assert.Equal(t, []Event{text("chat-7", SourceReply, "Let me look.", true)}, join(hub).received())

	page := join(hub)
	page.received()
	saved := store.Message{ID: 3, JobID: 7, Role: store.RoleAgent, Text: "Let me look."}
	hub.MessageSaved(saved)
	assert.Equal(t, []Event{{Message: &saved}}, page.received())
	assert.Empty(t, join(hub).received())
}

func TestTheTextOfAnEndedRunIsDropped(t *testing.T) {
	hub, _ := newHub()
	run := hub.Follow(store.Job{ID: 7, PublicID: "chat-7"})
	run.Begin(SourceReply)
	run.Write("Let me")

	run.End()
	run.Write(" look.")

	assert.Empty(t, join(hub).received())
}

func TestAnOldRunWindingDownDoesNotTouchTheNewRunsText(t *testing.T) {
	hub, _ := newHub()
	old := hub.Follow(store.Job{ID: 7, PublicID: "chat-7"})
	old.Begin(SourceReply)
	old.Write("old")
	restarted := hub.Follow(store.Job{ID: 7, PublicID: "chat-7"})
	restarted.Begin(SourceReply)
	restarted.Write("new")

	old.Write(" more")
	old.End()

	assert.Equal(t, []Event{text("chat-7", SourceReply, "new", true)}, join(hub).received())
}

func TestAPageThatFallsTooFarBehindIsCutOffAndTheOthersCarryOn(t *testing.T) {
	hub, _ := newHub()
	slow, quick := join(hub), join(hub)
	run := hub.Follow(store.Job{ID: 7, PublicID: "chat-7"})
	run.Begin(SourceReply)

	for range backlog {
		run.Write("a")
		require.Len(t, quick.received(), 1)
	}
	assert.False(t, slow.cut.Load())
	run.Write("b")

	assert.True(t, slow.cut.Load())
	assert.Len(t, slow.received(), backlog)
	assert.Equal(t, []Event{text("chat-7", SourceReply, "b", false)}, quick.received())
	assert.Equal(t, []Event{text("chat-7", SourceReply, strings.Repeat("a", backlog)+"b", true)}, join(hub).received())
}

func TestWhenAJobCannotBeReadEveryPageIsCutOffToReadItAgain(t *testing.T) {
	hub, jobs := newHub(store.Job{ID: 7})
	jobs.err = errors.New("disk I/O error")
	page := join(hub)

	hub.JobChanged(context.Background(), 7)

	assert.True(t, page.cut.Load())
	assert.Empty(t, page.received())
}

func TestClosingCutsOffEveryPageAndAnyThatJoinLater(t *testing.T) {
	hub, _ := newHub()
	page := join(hub)

	hub.Close()

	assert.True(t, page.cut.Load())
	assert.True(t, join(hub).cut.Load())
}

func TestADeletedJobIsAnnouncedOnceAndItsRunFallsSilent(t *testing.T) {
	job := store.Job{ID: 7, PublicID: "chat-7"}
	hub, jobs := newHub(job)
	page := join(hub)
	run := hub.Follow(job)
	run.Begin(SourceReply)
	delete(jobs.jobs, 7)

	hub.JobDeleted(job)
	run.Write("too late")
	hub.JobChanged(context.Background(), 7)

	assert.Equal(t, []Event{{Deleted: "chat-7"}}, page.received())
	assert.False(t, page.cut.Load())
}
