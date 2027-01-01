package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func ignoreOutput(string) {}

func helperAnswering(t *testing.T, answer http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	return NewClient(server.URL, testKey)
}

func TestRunSendsTheCommandWithTheKeyAndPassesItsOutputOnAsItArrives(t *testing.T) {
	var method, path, key, sent string
	var printed []string
	client := helperAnswering(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		method, path, key, sent = r.Method, r.URL.Path, r.Header.Get("Authorization"), string(body)
		fmt.Fprint(w, `{"output":"one\n"}`+"\n"+`{"output":"two\n"}`+"\n"+`{"exit_code":3,"output_cut":true}`+"\n")
	})

	result, err := client.Run(context.Background(), Command{JobID: 7, Command: `echo "hi"`, Seconds: 90}, func(text string) { printed = append(printed, text) })

	require.NoError(t, err)
	assert.Equal(t, Result{Output: "one\ntwo\n", ExitCode: 3, OutputCut: true}, result)
	assert.Equal(t, []string{"one\n", "two\n"}, printed)
	assert.Equal(t, http.MethodPost, method)
	assert.Equal(t, "/commands", path)
	assert.Equal(t, "Bearer "+testKey, key)
	assert.JSONEq(t, `{"job_id":7,"command":"echo \"hi\"","seconds":90}`, sent)
}

func TestRunReportsACommandThatTimedOut(t *testing.T) {
	client := helperAnswering(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"output":"started\n"}`+"\n"+`{"timed_out":true}`+"\n")
	})

	result, err := client.Run(context.Background(), Command{JobID: 7, Command: "sleep 1000"}, ignoreOutput)

	require.NoError(t, err)
	assert.Equal(t, Result{Output: "started\n", TimedOut: true}, result)
}

func TestRunReadsAPieceOfOutputOfAnySize(t *testing.T) {
	long := strings.Repeat("a", MaxOutput)
	client := helperAnswering(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(Line{Output: long})
		fmt.Fprint(w, `{"exit_code":0}`+"\n")
	})

	result, err := client.Run(context.Background(), Command{JobID: 7, Command: "cat big"}, ignoreOutput)

	require.NoError(t, err)
	assert.Equal(t, long, result.Output)
}

func TestRunFailsWhenTheAnswerStopsBeforeItsClosingLine(t *testing.T) {
	client := helperAnswering(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"output":"one\n"}`+"\n")
	})

	_, err := client.Run(context.Background(), Command{JobID: 7, Command: "ls"}, ignoreOutput)

	assert.ErrorContains(t, err, "the sandbox stopped answering before the command ended")
}

func TestRunFailsWithTheHelpersReasonWhenItRefuses(t *testing.T) {
	client := helperAnswering(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "the key is missing or wrong", http.StatusUnauthorized)
	})

	_, err := client.Run(context.Background(), Command{JobID: 7, Command: "ls"}, ignoreOutput)

	assert.EqualError(t, err, "the sandbox refused the command: the key is missing or wrong")
}

func TestRunFailsPlainlyWhenTheHelperCannotBeReached(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	client := NewClient(server.URL, testKey)
	server.Close()

	_, err := client.Run(context.Background(), Command{JobID: 7, Command: "ls"}, ignoreOutput)

	assert.ErrorContains(t, err, "the sandbox could not be reached")
}

func TestCancellingRunClosesTheRequest(t *testing.T) {
	closed := make(chan struct{})
	client := helperAnswering(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		fmt.Fprint(w, `{"output":"started\n"}`+"\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(closed)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := client.Run(ctx, Command{JobID: 7, Command: "sleep 1000"}, ignoreOutput)

	assert.ErrorIs(t, err, context.DeadlineExceeded)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the helper never saw the request close")
	}
}

func TestCheckKeyWantsSixtyFourHexCharacters(t *testing.T) {
	assert.NoError(t, CheckKey(testKey))
	for _, key := range []string{"", "short", testKey + "0", strings.Repeat("g", 64)} {
		assert.ErrorContains(t, CheckKey(key), KeyVariable, key)
	}
}
