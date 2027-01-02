package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/internet"
)

func TestOpenedSitesLastUntilTheLevelChanges(t *testing.T) {
	database, _ := openTemp(t)
	job, _, err := database.CreateJob(t.Context(), NewJob{Title: "Jam", Model: "p/m", Web: true, Commands: true, Internet: internet.Limited, Message: NewMessage{Text: "Jam"}}, noon)
	require.NoError(t, err)
	for _, site := range []string{"github.com", "codeload.github.com"} {
		opened, err := database.OpenSite(t.Context(), job.ID, site)
		require.NoError(t, err)
		assert.True(t, opened)
	}
	access, err := database.Internet(t.Context(), job.ID)
	require.NoError(t, err)
	assert.Equal(t, internet.Access{Level: internet.Limited, Sites: []string{"github.com", "codeload.github.com"}}, access)

	limited, full := internet.Limited, internet.Full
	changed, _, err := database.ChangeJob(t.Context(), job.ID, JobChange{Internet: &limited})
	require.NoError(t, err)
	assert.Len(t, changed.OpenedSites, 2)
	changed, _, err = database.ChangeJob(t.Context(), job.ID, JobChange{Internet: &full})
	require.NoError(t, err)
	assert.Equal(t, internet.Full, changed.Internet)
	assert.Empty(t, changed.OpenedSites)
	opened, err := database.OpenSite(t.Context(), job.ID, "github.com")
	require.NoError(t, err)
	assert.False(t, opened)

	off := false
	_, _, err = database.ChangeJob(t.Context(), job.ID, JobChange{Commands: &off})
	require.NoError(t, err)
	access, err = database.Internet(t.Context(), job.ID)
	require.NoError(t, err)
	assert.Equal(t, internet.Offline, access.Level)
}

func TestOpenedSitesDoNotCountWhileTheWebIsOff(t *testing.T) {
	database, _ := openTemp(t)
	job, _, err := database.CreateJob(t.Context(), NewJob{Title: "Jam", Model: "p/m", Web: true, Commands: true, Internet: internet.Limited, Message: NewMessage{Text: "Jam"}}, noon)
	require.NoError(t, err)
	_, err = database.OpenSite(t.Context(), job.ID, "github.com")
	require.NoError(t, err)
	sites := func() []string {
		access, err := database.Internet(t.Context(), job.ID)
		require.NoError(t, err)
		assert.Equal(t, internet.Limited, access.Level)
		return access.Sites
	}
	on, off := true, false
	assert.Equal(t, []string{"github.com"}, sites())

	_, _, err = database.ChangeJob(t.Context(), job.ID, JobChange{Web: &off})
	require.NoError(t, err)
	assert.Empty(t, sites())
	_, _, err = database.ChangeJob(t.Context(), job.ID, JobChange{Web: &on})
	require.NoError(t, err)
	assert.Equal(t, []string{"github.com"}, sites())

	require.NoError(t, database.SetSetting(t.Context(), WebAccessSetting, SwitchOff, noon))
	assert.Empty(t, sites())
}
