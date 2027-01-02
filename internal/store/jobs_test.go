package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const versionSeven = `^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`

func newJob(t *testing.T, s *Store, title string) Job {
	t.Helper()
	job, _, err := s.CreateJob(context.Background(), NewJob{Title: title, Model: "openai/test-model", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: NewMessage{Text: "first message"}}, noon)
	require.NoError(t, err)
	return job
}

func TestCreateJobStoresAQueuedJobWithItsFirstOwnerMessage(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	job, message, err := s.CreateJob(ctx, NewJob{Title: "Sort the photos", Model: "openai/test-model", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: NewMessage{Text: "Sort the photos\nby year"}}, noon)

	require.NoError(t, err)
	assert.Equal(t, Job{ID: 1, PublicID: job.PublicID, Title: "Sort the photos", Status: StatusQueued, Model: "openai/test-model", SafetyCheck: true, Web: true, Commands: true, Memory: true, Internet: "offline", Jam: "raspberry", CreatedAt: noon, UpdatedAt: noon}, job)
	assert.Equal(t, Message{ID: 1, JobID: 1, JobPublicID: job.PublicID, Role: RoleOwner, Text: "Sort the photos\nby year", Content: `{"text":"Sort the photos\nby year"}`, CreatedAt: noon}, message)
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

func TestChatsCreatedAtOnceGetDifferentRandomIDs(t *testing.T) {
	s, _ := openTemp(t)
	const together = 20
	created := make(chan Job, together)
	start := make(chan struct{})
	var all sync.WaitGroup
	for range together {
		all.Go(func() {
			<-start
			job, _, err := s.CreateJob(context.Background(), NewJob{Title: "at once", Model: "openai/test-model", SafetyCheck: true, Web: true, Commands: true, Memory: true, Message: NewMessage{Text: "hello"}}, noon)
			assert.NoError(t, err)
			created <- job
		})
	}
	close(start)
	all.Wait()
	close(created)

	seen := map[string]bool{}
	for job := range created {
		assert.Regexp(t, versionSeven, job.PublicID)
		seen[job.PublicID] = true
		found, ok, err := s.FindJobByPublicID(context.Background(), job.PublicID)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, job, found)
	}
	assert.Len(t, seen, together)
}

func TestAJobIsNotFoundByItsPrivateNumber(t *testing.T) {
	s, _ := openTemp(t)
	newJob(t, s, "one")

	_, ok, err := s.FindJobByPublicID(context.Background(), "1")

	require.NoError(t, err)
	assert.False(t, ok)
}

func TestJobsFromBeforeRandomIDsGetOneThatSortsByWhenTheyWereCreated(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "jamjar.db"))
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	created := storedTime(time.Now().Add(-time.Hour))
	earlier := fstest.MapFS{}
	for _, name := range shippedMigrations[:9] {
		body, err := migrationFiles.ReadFile("migrations/" + name)
		require.NoError(t, err)
		earlier["migrations/"+name] = &fstest.MapFile{Data: body}
	}
	require.NoError(t, migrate(ctx, db, earlier))
	for _, title := range []string{"one", "two", "three"} {
		_, err := db.Exec("INSERT INTO jobs (title, status, created_at, updated_at) VALUES (?, 'done', ?, ?)", title, formatTime(created), formatTime(created))
		require.NoError(t, err)
	}
	_, err = db.Exec("INSERT INTO messages (job_id, role, content_text, content_json, created_at) VALUES (2, 'owner', 'hello', '{}', ?)", formatTime(created))
	require.NoError(t, err)

	require.NoError(t, migrate(ctx, db, migrationFiles))

	s := &Store{db: db}
	newest := newJob(t, s, "four")
	listed, err := s.ListJobs(ctx, nil, 10)
	require.NoError(t, err)
	require.Len(t, listed, 4)
	slices.SortFunc(listed, func(a, b Job) int { return strings.Compare(b.PublicID, a.PublicID) })
	assert.Equal(t, newest, listed[0])
	for place, title := range []string{"three", "two", "one"} {
		job := listed[place+1]
		assert.Equal(t, title, job.Title)
		assert.Equal(t, int64(3-place), job.ID)
		assert.Regexp(t, versionSeven, job.PublicID)
		milliseconds, err := strconv.ParseInt(strings.ReplaceAll(job.PublicID[:13], "-", ""), 16, 64)
		require.NoError(t, err)
		assert.Equal(t, created.UnixMilli(), milliseconds)
	}
	messages, err := s.JobMessages(ctx, 2)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, listed[2].PublicID, messages[0].JobPublicID)
}

func TestEachNewJobTakesTheJamColourAfterTheNewestJobs(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	var jams []string
	for range 7 {
		jams = append(jams, newJob(t, s, "a job").Jam)
	}

	assert.Equal(t, []string{"raspberry", "apricot", "greengage", "blackcurrant", "blueberry", "raspberry", "apricot"}, jams)
	listed, err := s.ListJobs(ctx, nil, 3)
	require.NoError(t, err)
	assert.Equal(t, []string{"apricot", "raspberry", "blueberry"}, []string{listed[0].Jam, listed[1].Jam, listed[2].Jam})
}

func TestAJobKeepsItsJamColourWhenItChanges(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	newJob(t, s, "one")
	second := newJob(t, s, "two")

	stopped, _, err := s.StopJob(ctx, second.ID, noon)
	require.NoError(t, err)
	replied, _, _, err := s.AddOwnerMessage(ctx, second.ID, NewMessage{Text: "go on"}, noon)
	require.NoError(t, err)

	assert.Equal(t, "apricot", stopped.Jam)
	assert.Equal(t, "apricot", replied.Jam)
}

func TestTheDatabaseRefusesAnUnknownJamColour(t *testing.T) {
	s, _ := openTemp(t)
	job := newJob(t, s, "one")

	_, err := s.db.Exec("UPDATE jobs SET jam = 'marmalade' WHERE id = ?", job.ID)

	require.Error(t, err)
}

func TestJobsFromBeforeTheColoursGetThemInTurn(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "jamjar.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	earlier := fstest.MapFS{}
	for _, name := range shippedMigrations[:5] {
		body, err := migrationFiles.ReadFile("migrations/" + name)
		require.NoError(t, err)
		earlier["migrations/"+name] = &fstest.MapFile{Data: body}
	}
	require.NoError(t, migrate(ctx, db, earlier))
	for _, id := range []int{1, 2, 4, 5, 6, 9} {
		_, err := db.Exec("INSERT INTO jobs (id, title, status, model, created_at, updated_at) VALUES (?, 'old', 'done', 'openai/m', '', '')", id)
		require.NoError(t, err)
	}

	require.NoError(t, migrate(ctx, db, migrationFiles))

	var jams string
	require.NoError(t, db.QueryRow("SELECT group_concat(jam, ' ') FROM (SELECT jam FROM jobs ORDER BY id)").Scan(&jams))
	assert.Equal(t, "raspberry apricot greengage blackcurrant blueberry raspberry", jams)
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

	firstPage, err := s.ListJobs(ctx, nil, 2)
	require.NoError(t, err)
	secondPage, err := s.ListJobs(ctx, &PageMark{UpdatedAt: firstPage[1].UpdatedAt, PublicID: firstPage[1].PublicID}, 2)
	require.NoError(t, err)

	assert.Equal(t, []int64{5, 4}, []int64{firstPage[0].ID, firstPage[1].ID})
	assert.Equal(t, []int64{3, 2}, []int64{secondPage[0].ID, secondPage[1].ID})
}

func TestListJobsPutsTheLatestActivityFirst(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	for _, title := range []string{"one", "two", "three"} {
		newJob(t, s, title)
	}
	_, _, _, err := s.AddOwnerMessage(ctx, 1, NewMessage{Text: "go on"}, noon.Add(time.Hour))
	require.NoError(t, err)

	firstPage, err := s.ListJobs(ctx, nil, 2)
	require.NoError(t, err)
	secondPage, err := s.ListJobs(ctx, &PageMark{UpdatedAt: firstPage[1].UpdatedAt, PublicID: firstPage[1].PublicID}, 2)
	require.NoError(t, err)

	assert.Equal(t, []int64{1, 3}, []int64{firstPage[0].ID, firstPage[1].ID})
	require.Len(t, secondPage, 1)
	assert.Equal(t, int64(2), secondPage[0].ID)
}

func TestListJobsNeedingTheOwnerLeavesOutTheRest(t *testing.T) {
	s, _ := openTemp(t)
	for _, status := range []string{StatusFailed, StatusQueued, StatusRunning, StatusWaiting, StatusDone, StatusStopped} {
		job := newJob(t, s, status)
		require.NoError(t, s.SetJobStatus(context.Background(), job.ID, status, noon))
	}

	jobs, err := s.ListJobsNeedingTheOwner(context.Background())

	require.NoError(t, err)
	require.Len(t, jobs, 2)
	assert.Equal(t, []string{StatusWaiting, StatusFailed}, []string{jobs[0].Status, jobs[1].Status})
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

		updated, message, found, err := s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: "and another thing"}, later)

		require.NoError(t, err, before)
		assert.True(t, found, before)
		assert.Equal(t, after, updated.Status, before)
		assert.Equal(t, later, updated.UpdatedAt, before)
		assert.Equal(t, Message{ID: 2, JobID: job.ID, JobPublicID: job.PublicID, Role: RoleOwner, Text: "and another thing", Content: `{"text":"and another thing"}`, CreatedAt: later}, message, before)
	}
}

func TestAddOwnerMessageReportsAMissingJobAndStoresNothing(t *testing.T) {
	s, _ := openTemp(t)

	_, _, found, err := s.AddOwnerMessage(context.Background(), 7, NewMessage{Text: "hello"}, noon)

	require.NoError(t, err)
	assert.False(t, found)
	var messages int
	require.NoError(t, s.db.QueryRow("SELECT count(*) FROM messages").Scan(&messages))
	assert.Equal(t, 0, messages)
}

func TestStopJobStopsOnlyAJobThatHasNotEnded(t *testing.T) {
	later := noon.Add(time.Hour)
	for before, wanted := range map[string]EndOutcome{
		StatusQueued:  Ended,
		StatusRunning: Ended,
		StatusWaiting: Ended,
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
		if wanted == Ended {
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

func TestMarkJobDoneEndsAnyJobThatIsNotDone(t *testing.T) {
	later := noon.Add(time.Hour)
	for before, wanted := range map[string]EndOutcome{
		StatusQueued:  Ended,
		StatusRunning: Ended,
		StatusWaiting: Ended,
		StatusFailed:  Ended,
		StatusStopped: Ended,
		StatusDone:    AlreadyEnded,
	} {
		s, _ := openTemp(t)
		job := newJob(t, s, "one")
		require.NoError(t, s.SetJobStatus(t.Context(), job.ID, before, noon))

		updated, outcome, err := s.MarkJobDone(t.Context(), job.ID, later)

		require.NoError(t, err, before)
		assert.Equal(t, wanted, outcome, before)
		assert.Equal(t, StatusDone, updated.Status, before)
	}
	s, _ := openTemp(t)
	_, outcome, err := s.MarkJobDone(t.Context(), 9, later)
	require.NoError(t, err)
	assert.Equal(t, JobMissing, outcome)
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
