package sandboxd

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/sandbox"
)

func (w *world) addFile(name, content string) (string, error) {
	return sandbox.NewClient(w.server.URL, testKey).AddFile(context.Background(), sandbox.File{JobID: 1, Name: name, Size: int64(len(content))}, strings.NewReader(content))
}

func (w *world) added(name, content string) string {
	w.t.Helper()
	saved, err := w.addFile(name, content)
	require.NoError(w.t, err)
	return saved
}

func TestAnAddedFileIsTheJobsOwnInItsUploadsFolder(t *testing.T) {
	w := newRootWorld(t, nil)

	assert.Equal(t, "-two words.txt", w.added("-two words.txt", "hello"))
	assert.Equal(t, "nothing", w.added("nothing", ""))

	output, closing := w.run(1, "cat './uploads/-two words.txt'; stat --format ' %a %u' './uploads/-two words.txt'; ls -A uploads")
	assert.Equal(t, exited(0), closing)
	assert.Equal(t, "hello 600 100001\n-two words.txt\nnothing\n", output)
}

func TestATakenNameGetsANumber(t *testing.T) {
	w := newRootWorld(t, nil)
	for _, wanted := range []string{"report.pdf", "report-2.pdf", "report-3.pdf"} {
		assert.Equal(t, wanted, w.added("report.pdf", wanted))
	}
	assert.Equal(t, ".env", w.added(".env", "one"))
	assert.Equal(t, ".env-2", w.added(".env", "two"))
	output, _ := w.run(1, "cat uploads/report.pdf uploads/report-3.pdf")
	assert.Equal(t, "report.pdfreport-3.pdf", output)
}

func TestAFileNeverFollowsALinkOutOfTheJobsReach(t *testing.T) {
	w := newRootWorld(t, nil)
	outside := filepath.Join(w.jobs, "outside")
	require.NoError(t, os.Mkdir(outside, 0o755))
	_, closing := w.run(1, "ln -s ../outside uploads")
	require.Equal(t, exited(0), closing)

	_, err := w.addFile("report.pdf", "hello")

	require.ErrorContains(t, err, "the file could not be saved")
	entries, err := os.ReadDir(outside)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestAFileThatBreaksOffLeavesNothingBehind(t *testing.T) {
	w := newRootWorld(t, nil)
	_, err := sandbox.NewClient(w.server.URL, testKey).AddFile(context.Background(), sandbox.File{JobID: 1, Name: "half.txt", Size: 10}, strings.NewReader("half"))
	require.Error(t, err)
	output, _ := w.run(1, "ls -A uploads 2>/dev/null")
	assert.Empty(t, output)
}

func TestBadFilesAreRefused(t *testing.T) {
	w := newWorld(t, nil)
	for query, status := range map[string]int{
		"job_id=0&name=a":     http.StatusBadRequest,
		"job_id=1&name=":      http.StatusBadRequest,
		"job_id=1&name=..":    http.StatusBadRequest,
		"job_id=1&name=a%2Fb": http.StatusBadRequest,
	} {
		request, err := http.NewRequest(http.MethodPost, w.server.URL+"/files?"+query, strings.NewReader("x"))
		require.NoError(t, err)
		request.Header.Set("Authorization", sandbox.Authorization(testKey))
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		assert.Equal(t, status, response.StatusCode, query)
	}
	_, err := sandbox.NewClient(w.server.URL, testKey).AddFile(context.Background(), sandbox.File{JobID: 1, Name: "big", Size: sandbox.MaxFileSize + 1}, io.LimitReader(strings.NewReader(""), 0))
	require.Error(t, err)
}
