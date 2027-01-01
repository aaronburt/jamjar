package store

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func memoryOf(t *testing.T, s *Store) Memory {
	t.Helper()
	memory, err := s.Memory(context.Background())
	require.NoError(t, err)
	return memory
}

func noteTexts(memory Memory) []string {
	texts := []string{}
	for _, note := range memory.Notes {
		texts = append(texts, note.Text)
	}
	return texts
}

func fillMemory(t *testing.T, s *Store) {
	t.Helper()
	for index := range 16 {
		require.NoError(t, s.AddNote(context.Background(), strings.Repeat(string(rune('a'+index)), NoteLength.Start), noon))
	}
}

func TestTheOwnersOwnNotesAreKeptAtOnceNewestFirst(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()

	require.NoError(t, s.AddNote(ctx, "  Bins go out\n on Tuesday  nights. ", noon))
	require.NoError(t, s.AddNote(ctx, "Prefers pounds.", noon.Add(time.Hour)))

	memory := memoryOf(t, s)
	assert.Equal(t, []Note{
		{ID: 2, Text: "Prefers pounds.", UpdatedAt: noon.Add(time.Hour)},
		{ID: 1, Text: "Bins go out on Tuesday nights.", UpdatedAt: noon},
	}, memory.Notes)
	assert.Equal(t, 45, memory.Size())

	require.NoError(t, s.ChangeNote(ctx, 1, "Bins go out on Monday nights.", noon.Add(2*time.Hour)))
	assert.Equal(t, []string{"Bins go out on Monday nights.", "Prefers pounds."}, noteTexts(memoryOf(t, s)))

	require.NoError(t, s.DeleteNote(ctx, 2, noon))
	assert.Equal(t, []string{"Bins go out on Monday nights."}, noteTexts(memoryOf(t, s)))
	assert.ErrorIs(t, s.DeleteNote(ctx, 2, noon), ErrNoteMissing)
	assert.ErrorIs(t, s.ChangeNote(ctx, 2, "Gone", noon), ErrNoteMissing)
}

func TestANoteIsRefusedWhenItIsEmptyTooLongOrAlreadyThere(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	require.NoError(t, s.AddNote(ctx, "Prefers pounds.", noon))
	require.NoError(t, s.AddNote(ctx, strings.Repeat("é", NoteLength.Start), noon))

	assert.ErrorIs(t, s.AddNote(ctx, " \n ", noon), ErrNoteEmpty)
	assert.ErrorIs(t, s.AddNote(ctx, strings.Repeat("x", NoteLength.Start+1), noon), NoteTooLongError{Most: 500})
	assert.ErrorIs(t, s.AddNote(ctx, "Prefers pounds.", noon), ErrNoteKnown)
	assert.ErrorIs(t, s.ChangeNote(ctx, 2, "Prefers pounds.", noon), ErrNoteKnown)
	assert.NoError(t, s.ChangeNote(ctx, 1, "Prefers pounds.", noon))
}

func TestASuggestedNoteIsNotInMemoryUntilItIsAllowed(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := newJob(t, s, "Trains")

	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteAdd, Text: "No early trains."}, noon))
	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteAdd, Text: "Likes tea."}, noon))

	memory := memoryOf(t, s)
	assert.Empty(t, memory.Notes)
	assert.Equal(t, NoteRequest{ID: 1, Action: NoteAdd, Text: "No early trains.", JobPublicID: job.PublicID, JobTitle: "Trains", CreatedAt: noon}, memory.Waiting[0])

	later := noon.Add(time.Hour)
	require.NoError(t, s.AnswerNoteRequest(ctx, 1, true, later))
	require.NoError(t, s.AnswerNoteRequest(ctx, 2, false, later))

	memory = memoryOf(t, s)
	assert.Equal(t, []Note{{ID: 1, Text: "No early trains.", JobPublicID: job.PublicID, JobTitle: "Trains", UpdatedAt: later}}, memory.Notes)
	assert.Empty(t, memory.Waiting)
	assert.ErrorIs(t, s.AnswerNoteRequest(ctx, 1, true, later), ErrNoteRequestMissing)
}

func TestASuggestedChangeOrRemovalLeavesTheNoteAloneUntilItIsAllowed(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := newJob(t, s, "Trains")
	require.NoError(t, s.AddNote(ctx, "one", noon))
	require.NoError(t, s.AddNote(ctx, "two", noon))

	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteChange, NoteID: 1, Text: "first"}, noon))
	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteRemove, NoteID: 2, Text: "ignored"}, noon))
	assert.Equal(t, []string{"two", "one"}, noteTexts(memoryOf(t, s)))
	assert.ErrorIs(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteRemove, NoteID: 1}, noon), ErrNoteBusy)
	assert.ErrorIs(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteRemove, NoteID: 9}, noon), ErrNoteMissing)

	require.NoError(t, s.AnswerNoteRequest(ctx, 1, true, noon))
	require.NoError(t, s.AnswerNoteRequest(ctx, 2, true, noon))
	memory := memoryOf(t, s)
	assert.Equal(t, []string{"first"}, noteTexts(memory))
	assert.Equal(t, job.PublicID, memory.Notes[0].JobPublicID)
}

func TestASuggestionAlreadyKnownOrAlreadyWaitingIsRefused(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := newJob(t, s, "Trains")
	require.NoError(t, s.AddNote(ctx, "known", noon))
	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteAdd, Text: "waiting"}, noon))

	for _, text := range []string{"known", "waiting"} {
		assert.ErrorIs(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteAdd, Text: text}, noon), ErrNoteKnown, text)
	}
}

func TestAFullMemoryTakesNothingMoreUntilSomethingIsToBeRemoved(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := newJob(t, s, "Trains")
	fillMemory(t, s)
	long := strings.Repeat("z", NoteLength.Start)

	assert.ErrorIs(t, s.AddNote(ctx, long, noon), ErrMemoryFull)
	assert.ErrorIs(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteAdd, Text: long}, noon), ErrMemoryFull)

	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteRemove, NoteID: 1}, noon))
	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteAdd, Text: long}, noon))

	assert.ErrorIs(t, s.AnswerNoteRequest(ctx, 2, true, noon), ErrMemoryFull)
	assert.Len(t, memoryOf(t, s).Waiting, 2)
	require.NoError(t, s.AnswerNoteRequest(ctx, 1, true, noon))
	require.NoError(t, s.AnswerNoteRequest(ctx, 2, true, noon))
	assert.Equal(t, 8000, memoryOf(t, s).Size())
}

func TestDeletingANoteDropsWhatWasWaitingAboutIt(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := newJob(t, s, "Trains")
	require.NoError(t, s.AddNote(ctx, "one", noon))
	require.NoError(t, s.SuggestNote(ctx, job.ID, NoteRequest{Action: NoteChange, NoteID: 1, Text: "uno"}, noon))

	require.NoError(t, s.DeleteNote(ctx, 1, noon))

	assert.Equal(t, Memory{Notes: []Note{}, Waiting: []NoteRequest{}}, memoryOf(t, s))
}

func TestAChatsMemorySwitchIsKept(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job, _, err := s.CreateJob(ctx, NewJob{Title: "one", Model: "openai/test-model", Memory: true, Message: NewMessage{Text: "one"}}, noon)
	require.NoError(t, err)
	assert.True(t, job.Memory)

	off := false
	changed, found, err := s.ChangeJob(ctx, job.ID, JobChange{Memory: &off})
	require.NoError(t, err)
	assert.True(t, found)
	assert.False(t, changed.Memory)
}

func TestTheSizesOfNotesAndMemoryFollowTheSettings(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	require.NoError(t, s.SetSetting(ctx, NoteLength.Setting, "1000", noon))
	require.NoError(t, s.SetSetting(ctx, MemorySize.Setting, "2048", noon))

	require.NoError(t, s.AddNote(ctx, strings.Repeat("x", 1000), noon))
	require.NoError(t, s.AddNote(ctx, strings.Repeat("z", 1000), noon))
	assert.ErrorIs(t, s.AddNote(ctx, strings.Repeat("y", 1001), noon), NoteTooLongError{Most: 1000})
	assert.ErrorIs(t, s.AddNote(ctx, strings.Repeat("y", 49), noon), ErrMemoryFull)
}
