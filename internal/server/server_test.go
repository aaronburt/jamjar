package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeDatabase struct{ err error }

func (f fakeDatabase) Ping(context.Context) error { return f.err }

func get(t *testing.T, handler http.Handler, method, path string) (int, string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	body, err := io.ReadAll(recorder.Result().Body)
	require.NoError(t, err)
	return recorder.Code, string(body)
}

func quietLogger() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func TestHealthzAnswersOkWhenTheDatabaseResponds(t *testing.T) {
	status, body := get(t, New(fakeDatabase{}, quietLogger()), http.MethodGet, "/healthz")

	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "ok\n", body)
}

func TestHealthzAnswersAnErrorWhenTheDatabaseDoesNot(t *testing.T) {
	handler := New(fakeDatabase{err: errors.New("disk gone")}, quietLogger())

	status, body := get(t, handler, http.MethodGet, "/healthz")

	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.Equal(t, "database unavailable\n", body)
}

func TestHealthzRefusesOtherMethods(t *testing.T) {
	status, _ := get(t, New(fakeDatabase{}, quietLogger()), http.MethodPost, "/healthz")

	assert.Equal(t, http.StatusMethodNotAllowed, status)
}
