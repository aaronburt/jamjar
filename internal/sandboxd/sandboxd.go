package sandboxd

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync"

	"github.com/aaronburt/jamjar/internal/sandbox"
)

const (
	firstJobUser       = 100000
	maxRequestBodySize = 1 << 20
)

var errNotAJob = errors.New("job_id must be a job's id")

type Config struct {
	Key        string
	JobsFolder string
	MaxOutput  int
	Logger     *slog.Logger
}

type helper struct {
	config Config

	mu    sync.Mutex
	turns map[int64]chan struct{}
}

func New(config Config) http.Handler {
	h := &helper{config: config, turns: map[int64]chan struct{}{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /commands", h.postCommand)
	mux.HandleFunc("POST /files", h.postFile)
	mux.HandleFunc("DELETE /folders/{job}", h.deleteFolder)
	return h.requireKey(mux)
}

func (h *helper) requireKey(next http.Handler) http.Handler {
	wanted := []byte(sandbox.Authorization(h.config.Key))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), wanted) != 1 {
			http.Error(w, "the key is missing or wrong", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *helper) postCommand(w http.ResponseWriter, r *http.Request) {
	command, err := readCommand(http.MaxBytesReader(w, r.Body, maxRequestBodySize))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	endTurn, err := h.takeTurn(r.Context(), command.JobID)
	if err != nil {
		return
	}
	defer endTurn()

	running, err := h.start(command)
	if err != nil {
		h.config.Logger.Error("command could not start", "job", command.JobID, "error", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	answer := &answerWriter{lines: json.NewEncoder(w), flush: http.NewResponseController(w).Flush}
	closing, err := running.finish(r.Context(), answer.send)
	if err != nil {
		h.config.Logger.Error("command could not be cleaned up", "job", command.JobID, "error", err)
		panic(http.ErrAbortHandler)
	}
	answer.send(closing)
	if answer.err != nil && r.Context().Err() == nil {
		h.config.Logger.Error("command output could not be sent", "job", command.JobID, "error", answer.err)
	}
}

type answerWriter struct {
	lines *json.Encoder
	flush func() error
	err   error
}

func (a *answerWriter) send(line sandbox.Line) {
	if a.err == nil {
		a.err = errors.Join(a.lines.Encode(line), a.flush())
	}
}

func readCommand(body io.Reader) (sandbox.Command, error) {
	var command sandbox.Command
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&command); err != nil {
		return sandbox.Command{}, errors.New("the request is not a command in JSON")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return sandbox.Command{}, errors.New("the request holds more than one command")
	}
	if !isJob(command.JobID) {
		return sandbox.Command{}, errNotAJob
	}
	if strings.TrimSpace(command.Command) == "" {
		return sandbox.Command{}, errors.New("command must not be empty")
	}
	if command.Seconds < 1 || command.Seconds > sandbox.MaxSeconds {
		return sandbox.Command{}, fmt.Errorf("seconds must be from 1 to %d", sandbox.MaxSeconds)
	}
	return command, nil
}

func isJob(id int64) bool {
	return id >= 1 && id <= math.MaxInt32-firstJobUser
}

func (h *helper) takeTurn(ctx context.Context, jobID int64) (endTurn func(), err error) {
	h.mu.Lock()
	turn, known := h.turns[jobID]
	if !known {
		turn = make(chan struct{}, 1)
		h.turns[jobID] = turn
	}
	h.mu.Unlock()
	select {
	case turn <- struct{}{}:
		return func() { <-turn }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
