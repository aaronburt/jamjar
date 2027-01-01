package headings

import (
	"context"
	"errors"
	"io"
	"iter"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

type fakeStore struct {
	settings map[string]string
	chats    []store.JobSummary
	limit    int
}

func (f *fakeStore) Setting(_ context.Context, key string) (string, bool, error) {
	value, set := f.settings[key]
	return value, set, nil
}

func (f *fakeStore) Limit(_ context.Context, limit store.Limit) (int, error) {
	if value, set := f.settings[limit.Setting]; set {
		return strconv.Atoi(value)
	}
	return limit.Start, nil
}

func (f *fakeStore) RecentJobSummaries(_ context.Context, limit int) ([]store.JobSummary, error) {
	f.limit = limit
	return f.chats, nil
}

type fakeModel struct {
	answer   string
	requests []llm.Request
}

func (m *fakeModel) Stream(_ context.Context, request llm.Request) iter.Seq2[llm.Piece, error] {
	m.requests = append(m.requests, request)
	return func(yield func(llm.Piece, error) bool) {
		if m.answer == "" {
			yield(llm.Piece{}, errors.New("the provider is down"))
			return
		}
		if yield(llm.Piece{Text: m.answer}, nil) {
			yield(llm.Piece{End: &llm.End{}}, nil)
		}
	}
}

type fakeLive struct{ heard []string }

func (f *fakeLive) HeadingChanged(heading string) { f.heard = append(f.heard, heading) }

type harness struct {
	store  *fakeStore
	model  *fakeModel
	live   *fakeLive
	now    time.Time
	keeper *Keeper
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		store: &fakeStore{settings: map[string]string{
			ModelSetting:                      "openai/small",
			llm.ThinkingSetting(ModelSetting): "low",
			TimeZoneSetting:                   "Europe/London",
			agent.OwnerNameSetting:            "Sam",
		}},
		model: &fakeModel{answer: `{"heading":"Morning, Sam."}`},
		live:  &fakeLive{},
		now:   time.Date(2027, 7, 1, 8, 0, 0, 0, time.UTC),
	}
	h.keeper = New(Config{Store: h.store, Model: h.model, Live: h.live, Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)), Now: func() time.Time { return h.now }})
	return h
}

func (h *harness) check(t *testing.T) {
	t.Helper()
	require.NoError(t, h.keeper.Check(context.Background()))
}

func TestTheModelSeesTitlesSummariesAndStatesAndWritesTheHeading(t *testing.T) {
	h := newHarness(t)
	h.store.chats = []store.JobSummary{
		{Title: "Garden plan", Summary: "They want raised beds.", Status: store.StatusRunning},
		{Title: "Train times", Status: store.StatusDone},
	}
	h.model.answer = "```json\n{\"heading\":\" Morning, Sam.\\n Back to the garden plan? \"}\n```"

	h.check(t)

	require.Len(t, h.model.requests, 1)
	asked := h.model.requests[0]
	assert.Equal(t, "openai/small", asked.Model)
	assert.Equal(t, "low", asked.Thinking)
	assert.Empty(t, asked.Tools)
	assert.JSONEq(t, `{"owner_name":"Sam","part_of_day":"morning","recent_chats":[
		{"title":"Garden plan","summary":"They want raised beds.","state":"working"},
		{"title":"Train times","state":"done"}]}`, asked.Messages[0].Text)
	assert.Equal(t, 10, h.store.limit)
	assert.Equal(t, "Morning, Sam. Back to the garden plan?", h.keeper.Heading())
	assert.Equal(t, []string{"Morning, Sam. Back to the garden plan?"}, h.live.heard)
}

func TestEachPartOfTheOwnersDayGetsOneHeading(t *testing.T) {
	h := newHarness(t)
	parts := []string{}
	for at := time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC); at.Day() == 1; at = at.Add(time.Minute) {
		h.now = at
		before := len(h.model.requests)
		h.check(t)
		if len(h.model.requests) > before {
			_, part, _ := strings.Cut(h.model.requests[before].Messages[0].Text, `"part_of_day":"`)
			part, _, _ = strings.Cut(part, `"`)
			parts = append(parts, at.Format("15:04 ")+part)
		}
	}

	assert.Equal(t, []string{"00:00 night", "04:00 morning", "11:00 afternoon", "16:00 evening", "21:00 night"}, parts)
}

func TestTheOwnerCanMoveTheTimesAndTheNumberOfChats(t *testing.T) {
	h := newHarness(t)
	h.check(t)
	h.store.settings["heading_afternoon"] = "08:30"
	h.store.settings[Chats.Setting] = "3"

	h.check(t)

	require.Len(t, h.model.requests, 2)
	assert.Contains(t, h.model.requests[1].Messages[0].Text, `"part_of_day":"afternoon"`)
	assert.Equal(t, 3, h.store.limit)
}

func TestANewModelOrNameWritesANewHeadingAtOnce(t *testing.T) {
	h := newHarness(t)
	h.check(t)
	h.store.settings[ModelSetting] = "openai/other"
	h.check(t)
	h.store.settings[agent.OwnerNameSetting] = "Zoë"
	h.check(t)
	h.check(t)

	assert.Len(t, h.model.requests, 3)
}

func TestNothingIsAskedOrShownWithoutASwitchModelAndTimeZone(t *testing.T) {
	for name, change := range map[string]func(map[string]string){
		"switch off":   func(s map[string]string) { s[SwitchSetting] = outside.SwitchOff },
		"no model":     func(s map[string]string) { delete(s, ModelSetting) },
		"no time zone": func(s map[string]string) { delete(s, TimeZoneSetting) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.check(t)
			change(h.store.settings)

			h.check(t)

			assert.Len(t, h.model.requests, 1)
			assert.Empty(t, h.keeper.Heading())
			assert.Equal(t, []string{"Morning, Sam.", ""}, h.live.heard)
		})
	}
}

func TestAnUnusableAnswerShowsThePlainHeadingUntilTheNextPartOfTheDay(t *testing.T) {
	for name, answer := range map[string]string{
		"failed call": "",
		"not JSON":    "Morning!",
		"empty":       `{"heading":"  "}`,
		"too long":    `{"heading":"` + strings.Repeat("é", MaxLength+1) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.check(t)
			h.now = h.now.Add(4 * time.Hour)
			h.model.answer = answer

			require.Error(t, h.keeper.Check(context.Background()))
			assert.Empty(t, h.keeper.Heading())
			h.check(t)
			assert.Len(t, h.model.requests, 2)

			h.now = h.now.Add(5 * time.Hour)
			h.model.answer = `{"heading":"Evening, Sam."}`
			h.check(t)
			assert.Equal(t, "Evening, Sam.", h.keeper.Heading())
		})
	}
}

func TestOnlyRealTimesAndTimeZonesAreAccepted(t *testing.T) {
	for text, good := range map[string]bool{"05:00": true, "23:59": true, "24:00": false, "5:00": false, "": false, "noon": false} {
		_, ok := ReadTime(text)
		assert.Equal(t, good, ok, text)
	}
	for name, good := range map[string]bool{"Europe/London": true, "UTC": true, "": false, "Local": false, "Mars/Base": false, "../etc/passwd": false} {
		assert.Equal(t, good, IsTimeZone(name), name)
	}
}

func TestAHeadingThatCouldNameADeletedChatIsDropped(t *testing.T) {
	h := newHarness(t)
	h.store.chats = []store.JobSummary{{JobID: 7, Title: "Surprise party", Status: store.StatusDone}}
	h.check(t)

	h.keeper.ChatDeleted(8)
	assert.Equal(t, "Morning, Sam.", h.keeper.Heading())
	h.keeper.ChatDeleted(7)
	h.check(t)

	assert.Empty(t, h.keeper.Heading())
	assert.Equal(t, []string{"Morning, Sam.", ""}, h.live.heard)
	assert.Len(t, h.model.requests, 1)
}
