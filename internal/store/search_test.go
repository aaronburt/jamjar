package store

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func chatSaying(t *testing.T, s *Store, title string, messages ...string) Job {
	t.Helper()
	ctx := context.Background()
	job, _, err := s.CreateJob(ctx, NewJob{Title: title, Model: "openai/test-model", Message: NewMessage{Text: messages[0]}}, noon)
	require.NoError(t, err)
	for _, text := range messages[1:] {
		_, _, _, err := s.AddOwnerMessage(ctx, job.ID, NewMessage{Text: text}, noon)
		require.NoError(t, err)
	}
	return job
}

func searched(t *testing.T, s *Store, asked string) []string {
	t.Helper()
	results, err := s.Search(context.Background(), asked, 50)
	require.NoError(t, err)
	lines := []string{}
	for _, result := range results {
		lines = append(lines, result.Job.Title+": "+result.Snippet)
	}
	return lines
}

func TestSearchFindsPartsOfWordsInAnyCapitalsNewestChatFirst(t *testing.T) {
	s, _ := openTemp(t)
	chatSaying(t, s, "Compare", "Which Dryer is best?", "And which dryer is quiet?")
	chatSaying(t, s, "Trains", "To Whitby")
	chatSaying(t, s, "Cupboard", "Will two DRYERS fit?")

	assert.Equal(t, []string{"Cupboard: Will two DRYERS fit?", "Compare: And which dryer is quiet?"}, searched(t, s, "dryer"))
	assert.Empty(t, searched(t, s, "kettle"))
	assert.Empty(t, searched(t, s, "  "))
}

func TestSearchNeedsEveryWordInTheSameTitleOrMessage(t *testing.T) {
	s, _ := openTemp(t)
	chatSaying(t, s, "Apart", "a quiet room", "a dryer")
	chatSaying(t, s, "Together", "a dryer that is quiet")
	chatSaying(t, s, "Quiet dryers", "find some")

	assert.Equal(t, []string{"Quiet dryers: ", "Together: a dryer that is quiet"}, searched(t, s, "quiet dryer"))
}

func TestSearchLooksAtRepliesButNotAtToolOutput(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	job := runningJob(t, s, "Work")
	reply, err := s.AddAgentMessage(ctx, job.ID, "The **kettle** is on.", `{"text":"The **kettle** is on."}`, 1, 1, noon)
	require.NoError(t, err)
	_, err = s.AddToolMessage(ctx, job.ID, "teapot", `{}`, noon)
	require.NoError(t, err)

	results, err := s.Search(ctx, "KETTLE", 50)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, reply.ID, results[0].MessageID)
	assert.Equal(t, "The kettle is on.", results[0].Snippet)
	assert.Empty(t, searched(t, s, "teapot"))
}

func TestSearchStopsAtItsLimit(t *testing.T) {
	s, _ := openTemp(t)
	for _, title := range []string{"one", "two", "three"} {
		chatSaying(t, s, title, "tea")
	}

	results, err := s.Search(context.Background(), "tea", 2)

	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.Equal(t, "three", results[0].Job.Title)
	assert.Equal(t, "two", results[1].Job.Title)
}

func TestASnippetShowsTheWordsAroundTheMatchOnOneLine(t *testing.T) {
	long := strings.Repeat("before ", 40) + "the İstanbul\n\nferry " + strings.Repeat("after ", 40)

	cut := snippet(long, []string{"ferry"})

	assert.True(t, strings.HasPrefix(cut, "…before "), cut)
	assert.True(t, strings.HasSuffix(cut, "…"), cut)
	assert.Contains(t, cut, "the İstanbul ferry after")
	assert.LessOrEqual(t, len([]rune(cut)), snippetLength+2)
}
