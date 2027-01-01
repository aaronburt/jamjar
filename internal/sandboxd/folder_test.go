package sandboxd

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/sandbox"
)

func TestARemovedFolderTakesEverythingInItAndNothingElse(t *testing.T) {
	w := newRootWorld(t, nil)
	_, closing := w.run(2, "echo other > kept; chmod 755 .")
	require.Equal(t, exited(0), closing)
	_, closing = w.run(1, "mkdir -p deep/er; echo x > deep/er/file; ln -s ../2 link; chmod 000 deep/er deep .")
	require.Equal(t, exited(0), closing)
	client := sandbox.NewClient(w.server.URL, testKey)

	require.NoError(t, client.RemoveFolder(context.Background(), 1))
	require.NoError(t, client.RemoveFolder(context.Background(), 1))

	assert.NoDirExists(t, filepath.Join(w.jobs, "1"))
	assert.FileExists(t, filepath.Join(w.jobs, "2", "kept"))
}

func TestAFolderIsRemovedOnlyAfterItsRunningCommand(t *testing.T) {
	w := newRootWorld(t, nil)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		w.run(1, "touch started; sleep 0.5; echo late > file")
	}()
	require.Eventually(t, func() bool {
		found, err := filepath.Glob(filepath.Join(w.jobs, "1", "started"))
		return err == nil && len(found) == 1
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, sandbox.NewClient(w.server.URL, testKey).RemoveFolder(context.Background(), 1))

	<-ended
	assert.NoDirExists(t, filepath.Join(w.jobs, "1"))
}

func TestRemovingAFolderNeedsTheKeyAndAJob(t *testing.T) {
	w := newWorld(t, nil)
	require.ErrorContains(t, sandbox.NewClient(w.server.URL, "wrong").RemoveFolder(context.Background(), 1), "key")
	for _, job := range []string{"0", "one", "..%2F1"} {
		request, err := http.NewRequest(http.MethodDelete, w.server.URL+"/folders/"+job, http.NoBody)
		require.NoError(t, err)
		request.Header.Set("Authorization", sandbox.Authorization(testKey))
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		assert.Equal(t, http.StatusBadRequest, response.StatusCode, job)
	}
}
