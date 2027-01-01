package sandboxd

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/sandbox"
)

const testKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type world struct {
	t       *testing.T
	jobs    string
	server  *httptest.Server
	seconds int
}

func newWorld(t *testing.T, change func(*Config)) *world {
	t.Helper()
	jobs, err := os.MkdirTemp("", "jamjar-jobs-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(jobs) })
	require.NoError(t, os.Chmod(jobs, 0o711))
	config := Config{
		Key:        testKey,
		JobsFolder: jobs,
		MaxOutput:  1 << 20,
		Logger:     slog.New(slog.NewJSONHandler(io.Discard, nil)),
	}
	if change != nil {
		change(&config)
	}
	w := &world{t: t, seconds: 20, jobs: jobs, server: httptest.NewServer(New(config))}
	t.Cleanup(w.server.Close)
	return w
}

func newRootWorld(t *testing.T, change func(*Config)) *world {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("switching to a job's user needs root: run with go test -exec sudo ./internal/sandboxd")
	}
	return newWorld(t, change)
}

func (w *world) post(ctx context.Context, key, body string) *http.Response {
	w.t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, w.server.URL+"/commands", strings.NewReader(body))
	require.NoError(w.t, err)
	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := http.DefaultClient.Do(request)
	require.NoError(w.t, err)
	w.t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func body(jobID int64, command string) string {
	return bodyFor(jobID, command, 20)
}

func bodyFor(jobID int64, command string, seconds int) string {
	encoded, _ := json.Marshal(sandbox.Command{JobID: jobID, Command: command, Seconds: seconds})
	return string(encoded)
}

func (w *world) run(jobID int64, command string) (output string, closing sandbox.Line) {
	w.t.Helper()
	response := w.post(context.Background(), testKey, bodyFor(jobID, command, w.seconds))
	require.Equal(w.t, http.StatusOK, response.StatusCode)
	lines := bufio.NewScanner(response.Body)
	lines.Buffer(nil, 4<<20)
	closed := false
	for lines.Scan() {
		require.False(w.t, closed, "a line arrived after the closing line")
		var line sandbox.Line
		require.NoError(w.t, json.Unmarshal(lines.Bytes(), &line))
		if line.Closes() {
			closing, closed = line, true
			continue
		}
		output += line.Output
	}
	require.NoError(w.t, lines.Err())
	require.True(w.t, closed, "the answer had no closing line")
	return output, closing
}

func exited(code int) sandbox.Line {
	return sandbox.Line{ExitCode: &code}
}

func requireNothingRunning(t *testing.T, jobID int64) {
	t.Helper()
	require.Eventually(t, func() bool {
		running, err := hasProcesses(jobUser(jobID))
		require.NoError(t, err)
		return !running
	}, 5*time.Second, 10*time.Millisecond, "job %d still has processes", jobID)
}

func TestACommandWithoutTheKeyIsRefusedAndNotRun(t *testing.T) {
	w := newWorld(t, nil)

	for _, key := range []string{"", "wrong", strings.ToUpper(testKey)} {
		response := w.post(context.Background(), key, body(1, "echo hello"))
		assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
	}

	folders, err := os.ReadDir(w.jobs)
	require.NoError(t, err)
	assert.Empty(t, folders)
}

func TestARequestThatNamesNoJobOrNoCommandIsRefused(t *testing.T) {
	w := newWorld(t, nil)

	for _, request := range []string{
		``,
		`{"job_id":1}`,
		`{"command":"echo hello"}`,
		bodyFor(1, "echo hello", 0),
		bodyFor(1, "echo hello", sandbox.MaxSeconds+1),
		body(0, "echo hello"),
		body(-1, "echo hello"),
		body(1<<32, "echo hello"),
		body(1, "  "),
		`{"job_id":1,"command":"echo hello","user":0}`,
	} {
		response := w.post(context.Background(), testKey, request)
		assert.Equal(t, http.StatusBadRequest, response.StatusCode, request)
	}
}

func TestACommandRunsAsTheJobsOwnUserInItsOwnFolder(t *testing.T) {
	w := newRootWorld(t, nil)

	output, closing := w.run(7, `id -u; id -g; id -G; pwd; echo "$HOME"; stat -c '%a %u' .`)

	folder := filepath.Join(w.jobs, "7")
	assert.Equal(t, "100007\n100007\n100007\n"+folder+"\n"+folder+"\n700 100007\n", output)
	assert.Equal(t, exited(0), closing)
}

func TestOutputAndErrorsComeBackTogetherInOrderWithTheExitCode(t *testing.T) {
	w := newRootWorld(t, nil)

	output, closing := w.run(7, `echo one; echo two >&2; echo three; exit 3`)

	assert.Equal(t, "one\ntwo\nthree\n", output)
	assert.Equal(t, exited(3), closing)
}

func TestACommandKilledByASignalAnswersTheShellsExitCode(t *testing.T) {
	w := newRootWorld(t, nil)

	_, closing := w.run(7, `kill -KILL $$`)

	assert.Equal(t, exited(137), closing)
}

func TestFilesPersistBetweenCommandsAndShellStateDoesNot(t *testing.T) {
	w := newRootWorld(t, nil)

	w.run(7, `echo kept > note; NAME=lost; cd /`)
	output, _ := w.run(7, `cat note; echo "[$NAME]"; pwd`)

	assert.Equal(t, "kept\n[]\n"+filepath.Join(w.jobs, "7")+"\n", output)
}

func TestAJobCannotReadAnotherJobsFiles(t *testing.T) {
	w := newRootWorld(t, nil)
	shared, err := os.MkdirTemp("", "jamjar-shared-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(shared) })
	require.NoError(t, os.Chmod(shared, 0o1777))
	_, closing := w.run(1, `echo private > secret; echo private > `+shared+`/secret`)
	require.Equal(t, exited(0), closing)

	folder, folderClosing := w.run(2, `cat ../1/secret`)
	temporary, temporaryClosing := w.run(2, `cat `+shared+`/secret`)
	_, listClosing := w.run(2, `ls ..`)

	assert.Contains(t, folder, "Permission denied")
	assert.Equal(t, exited(1), folderClosing)
	assert.Contains(t, temporary, "Permission denied")
	assert.Equal(t, exited(1), temporaryClosing)
	assert.Equal(t, exited(2), listClosing)
}

func TestACommandCannotSeeTheKey(t *testing.T) {
	t.Setenv(sandbox.KeyVariable, testKey)
	w := newRootWorld(t, nil)

	environment, _ := w.run(7, `env`)
	parent, closing := w.run(7, `cat /proc/$PPID/environ`)

	assert.NotContains(t, environment, testKey)
	assert.Contains(t, environment, "/.local/bin:/usr/local/bin:/usr/bin:/bin\n")
	assert.Contains(t, environment, "LANG=C.UTF-8\n")
	assert.Contains(t, parent, "Permission denied")
	assert.Equal(t, exited(1), closing)
}

func TestACommandGoesOnlineOnlyThroughTheFilterWithItsPass(t *testing.T) {
	w := newRootWorld(t, nil)
	withPass, _ := json.Marshal(sandbox.Command{JobID: 7, Command: "env", Seconds: 20, Pass: "a.pass"})

	offline, _ := w.run(7, "env")
	online, err := io.ReadAll(w.post(t.Context(), testKey, string(withPass)).Body)

	require.NoError(t, err)
	assert.NotContains(t, strings.ToLower(offline), "proxy")
	for _, name := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY"} {
		assert.Contains(t, string(online), name+"="+internet.ProxyAddress("a.pass"))
	}
}

func TestACommandOverItsTimeIsStoppedAndSaysSo(t *testing.T) {
	w := newRootWorld(t, nil)
	w.seconds = 1
	began := time.Now()

	output, closing := w.run(7, `echo started; sleep 300`)

	assert.Equal(t, "started\n", output)
	assert.Equal(t, sandbox.Line{TimedOut: true}, closing)
	assert.Less(t, time.Since(began), 5*time.Second)
	requireNothingRunning(t, 7)
}

func TestEverythingACommandStartedStopsWhenItEnds(t *testing.T) {
	w := newRootWorld(t, nil)
	began := time.Now()

	output, closing := w.run(7, `setsid sleep 300 & (trap '' TERM HUP; sleep 300 &) ; echo done`)

	assert.Equal(t, "done\n", output)
	assert.Equal(t, exited(0), closing)
	assert.Less(t, time.Since(began), 5*time.Second)
	requireNothingRunning(t, 7)
}

func TestStoppingOneJobsCommandLeavesAnotherJobsRunning(t *testing.T) {
	w := newRootWorld(t, nil)
	other := w.post(context.Background(), testKey, body(8, `echo started; sleep 1; echo finished`))
	reader := bufio.NewReader(other.Body)
	first, err := reader.ReadString('\n')
	require.NoError(t, err)
	require.JSONEq(t, `{"output":"started\n"}`, first)

	_, closing := w.run(7, `true`)

	require.Equal(t, exited(0), closing)
	rest, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, `{"output":"finished\n"}`+"\n"+`{"exit_code":0}`+"\n", string(rest))
}

func TestOutputIsSentAsItAppearsAndClosingTheRequestStopsTheCommand(t *testing.T) {
	w := newRootWorld(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	response := w.post(ctx, testKey, body(7, `echo started; sleep 300`))
	first, err := bufio.NewReader(response.Body).ReadString('\n')
	require.NoError(t, err)
	require.JSONEq(t, `{"output":"started\n"}`, first)
	running, err := hasProcesses(jobUser(7))
	require.NoError(t, err)
	require.True(t, running)

	cancel()

	requireNothingRunning(t, 7)
}

func TestOutputPastTheLimitIsLeftOutAndTheCommandStillFinishes(t *testing.T) {
	w := newRootWorld(t, func(config *Config) { config.MaxOutput = 1000 })

	output, closing := w.run(7, `head -c 3000000 /dev/zero | tr '\0' a; echo finished > marker; exit 4`)
	marker, _ := w.run(7, `cat marker`)

	assert.Equal(t, strings.Repeat("a", 1000), output)
	code := 4
	assert.Equal(t, sandbox.Line{ExitCode: &code, OutputCut: true}, closing)
	assert.Equal(t, "finished\n", marker)
}

func TestCharactersSplitAcrossWritesArriveWhole(t *testing.T) {
	w := newRootWorld(t, nil)

	output, _ := w.run(7, `printf 'caf\xc3'; sleep 0.1; printf '\xa9 \xe2\x82'; sleep 0.1; printf '\xac \xff.'`)

	assert.Equal(t, "café € \ufffd.", output)
}

func TestAJobCannotTakeEveryProcessSlot(t *testing.T) {
	w := newRootWorld(t, nil)
	w.seconds = 1

	limit, _ := w.run(7, `ulimit -u; ulimit -u 500 2>/dev/null || echo refused`)
	started, closing := w.run(7, `for i in $(seq 1 400); do sleep 300 & echo; done 2>/dev/null`)

	assert.Equal(t, "150\nrefused\n", limit)
	assert.InDelta(t, 150, strings.Count(started, "\n"), 5)
	assert.True(t, closing.TimedOut)
	requireNothingRunning(t, 7)
}

func TestTwoCommandsOfOneJobTakeTurns(t *testing.T) {
	w := newRootWorld(t, nil)
	var wait sync.WaitGroup
	for range 3 {
		wait.Go(func() {
			output, closing := w.run(7, `test -e busy && echo overlapped; touch busy; sleep 0.1; rm busy; echo finished`)
			assert.Equal(t, "finished\n", output)
			assert.Equal(t, exited(0), closing)
		})
	}
	wait.Wait()
}
