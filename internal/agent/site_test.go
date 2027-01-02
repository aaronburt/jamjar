package agent

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

func siteCall(id, site string) llm.ToolCall {
	return llm.ToolCall{ID: id, Name: outside.SiteTool, Arguments: `{"site":"` + site + `","reason":"Get ` + site + `"}`}
}

func newSiteWorld(t *testing.T, gate *fakeGate, turns ...[]llm.ToolCall) *world {
	t.Helper()
	w := newWebWorld(t, gate, turns...)
	for index := range w.runner.tools {
		w.runner.tools[index].Describe = commandWords
	}
	w.runner.tools = append(w.runner.tools, OpenSiteTool(w.store, w.runner.live))
	w.runner.ownSite = "jam.example"
	w.start()
	return w
}

func onLevel(level string) store.NewJob {
	return store.NewJob{SafetyCheck: true, Web: true, Commands: true, Memory: true, Internet: level}
}

func TestTheSafetyCheckOpensASiteThatFits(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{allowed}}
	w := newSiteWorld(t, gate, turn(siteCall("c1", "GitHub.com")), turn(siteCall("c2", "github.com"), siteCall("c3", "pypi.org")))
	job := w.limitedJob(onLevel(internet.Limited))
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{
		"github.com is open to commands in this chat now.",
		"github.com is already open to commands in this chat.",
		"pypi.org is already open to commands in this chat.",
	}, w.results(job.ID))
	asked := gate.asked()
	require.Len(t, asked, 1)
	assert.Equal(t, outside.SiteTool, asked[0].Tool)
	assert.JSONEq(t, `{"site":"github.com"}`, string(asked[0].Arguments))
	assert.Equal(t, "Get GitHub.com", asked[0].StatedReason)
	access, err := w.store.Internet(t.Context(), job.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com"}, access.Sites)
}

func TestARefusedSiteStaysClosedAndTheSecondWaitsForTheOwner(t *testing.T) {
	gate := &fakeGate{verdicts: []outside.Verdict{refused, refused}}
	w := newSiteWorld(t, gate, turn(siteCall("c1", "github.com")), turn(siteCall("c2", "github.com")))
	job := w.limitedJob(onLevel(internet.Limited))
	assert.Equal(t, askingSiteNote, w.waitForStatus(job.ID, store.StatusWaiting).StatusNote)
	access, err := w.store.Internet(t.Context(), job.ID)
	require.NoError(t, err)
	assert.Empty(t, access.Sites)

	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)
	access, err = w.store.Internet(t.Context(), job.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com"}, access.Sites)
}

func TestWithTheSafetyCheckOffTheOwnerOpensEachSite(t *testing.T) {
	gate := &fakeGate{}
	w := newSiteWorld(t, gate, turn(siteCall("c1", "github.com")))
	asked := onLevel(internet.Limited)
	asked.SafetyCheck = false
	job := w.limitedJob(asked)
	w.waitForStatus(job.ID, store.StatusWaiting)
	assert.Empty(t, gate.asked())

	w.answer(job, store.AnswerDenied)
	w.waitForStatus(job.ID, store.StatusDone)
	assert.Equal(t, []string{deniedResult}, w.results(job.ID))
}

func TestSomeSitesAreNeverAskedAbout(t *testing.T) {
	gate := &fakeGate{}
	w := newSiteWorld(t, gate, turn(siteCall("c1", "jam.example"), siteCall("c2", "192.168.1.1"), siteCall("c3", "https://github.com/")))
	job := w.limitedJob(onLevel(internet.Limited))
	w.waitForStatus(job.ID, store.StatusDone)

	results := w.results(job.ID)
	require.Len(t, results, 3)
	assert.Equal(t, ownSiteResult, results[0])
	assert.Contains(t, results[1], "is not a website's name")
	assert.Contains(t, results[2], "is not a website's name")
	assert.Empty(t, gate.asked())
}

func TestEachLevelIsDescribedAndOnlyLimitedOpensSites(t *testing.T) {
	for level, kind := range map[string]struct {
		words string
		opens bool
	}{
		internet.Offline: {"a Linux machine with no internet.", false},
		internet.Limited: {"pip and npm can install packages", true},
		internet.Full:    {"access to public websites", false},
	} {
		w := newSiteWorld(t, &fakeGate{commands: false}, turn(siteCall("c1", "pypi.org")))
		job := w.limitedJob(onLevel(level))
		w.waitForStatus(job.ID, store.StatusDone)

		request := w.model.seen()[0]
		for _, tool := range request.Tools {
			if tool.Name == outside.CommandTool {
				assert.Contains(t, tool.Description, kind.words, level)
			}
		}
		assert.Equal(t, kind.opens, strings.Contains(strings.Join(toolNames(request), " "), outside.SiteTool), level)
		if !kind.opens {
			assert.Equal(t, []string{sitesClosedResult}, w.results(job.ID), level)
		}
	}
}

func TestCommandsAreAlwaysCheckedOnFull(t *testing.T) {
	for level, checked := range map[string]int{internet.Offline: 0, internet.Limited: 0, internet.Full: 1} {
		gate := &fakeGate{verdicts: []outside.Verdict{allowed}}
		w := newSiteWorld(t, gate, turn(commandCall("c1", "ls")))
		job := w.limitedJob(onLevel(level))
		w.waitForStatus(job.ID, store.StatusDone)
		assert.Len(t, gate.asked(), checked, level)
	}
}

func TestWithTheWebOffNoSiteCanBeOpened(t *testing.T) {
	for name, kind := range map[string]struct{ web, offEverywhere bool }{
		"in the chat": {false, false},
		"everywhere":  {true, true},
	} {
		t.Run(name, func(t *testing.T) {
			gate := &fakeGate{off: kind.offEverywhere}
			w := newSiteWorld(t, gate, turn(siteCall("c1", "github.com")))
			asked := onLevel(internet.Limited)
			asked.Web = kind.web
			job := w.limitedJob(asked)
			w.waitForStatus(job.ID, store.StatusDone)

			request := w.model.seen()[0]
			assert.Equal(t, []string{outside.CommandTool}, toolNames(request))
			assert.Contains(t, request.Tools[0].Description, "pip and npm can install packages. Programs go online")
			assert.NotContains(t, request.Tools[0].Description, outside.SiteTool)
			assert.Equal(t, []string{webOffResult}, w.results(job.ID))
			assert.Empty(t, gate.asked())
		})
	}
}

func TestASiteTheOwnerAllowsStaysClosedOnceTheWebIsOff(t *testing.T) {
	off := false
	w := newSiteWorld(t, &fakeGate{verdicts: []outside.Verdict{unclear}}, turn(siteCall("c1", "github.com")))
	job := w.limitedJob(onLevel(internet.Limited))
	w.waitForStatus(job.ID, store.StatusWaiting)
	w.change(job.ID, store.JobChange{Web: &off})
	w.answer(job, store.AnswerAllowed)
	w.waitForStatus(job.ID, store.StatusDone)

	assert.Equal(t, []string{webOffResult}, w.results(job.ID))
	found, _, err := w.store.FindJob(t.Context(), job.ID)
	require.NoError(t, err)
	assert.Empty(t, found.OpenedSites)
}
