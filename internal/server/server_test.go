package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
	"github.com/aaronburt/jamjar/internal/uploads"
)

const (
	firstPassword  = "correct horse battery"
	secondPassword = "staple tractor umbrella"
)

type fakeJobs struct {
	mu        sync.Mutex
	wakes     int
	cancelled []int64
}

func (f *fakeJobs) Wake() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wakes++
}

func (f *fakeJobs) Cancel(jobID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelled = append(f.cancelled, jobID)
}

func (f *fakeJobs) woken() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wakes
}

func (f *fakeJobs) cancelledJobs() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.cancelled...)
}

type fakeHeadings struct {
	heading string
	woken   int
	deleted []int64
}

func (f *fakeHeadings) Heading() string { return f.heading }

func (f *fakeHeadings) Wake() { f.woken++ }

func (f *fakeHeadings) ChatDeleted(jobID int64) { f.deleted = append(f.deleted, jobID) }

type harness struct {
	t        *testing.T
	handler  http.Handler
	store    *store.Store
	jobs     *fakeJobs
	headings *fakeHeadings
	models   *fakeModels
	keeper   *fakeKeeper
	live     *live.Hub
	clock    sync.Mutex
	now      time.Time
}

func newHarness(t *testing.T, publicURL string) *harness {
	t.Helper()
	database, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "jamjar.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	parsed, err := ParsePublicURL(publicURL)
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	h := &harness{t: t, store: database, jobs: &fakeJobs{}, headings: &fakeHeadings{}, models: &fakeModels{}, keeper: &fakeKeeper{saved: map[string]string{}}, live: live.NewHub(database, logger), now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}
	files, err := uploads.New(uploads.Config{Folder: filepath.Join(t.TempDir(), "uploads"), Store: database, Logger: logger, Now: func() time.Time { return h.now }})
	require.NoError(t, err)
	h.handler, err = New(Config{
		Files:     files,
		Store:     database,
		Logger:    logger,
		PublicURL: parsed,
		Page:      testPage,
		Models:    h.models,
		Providers: h.keeper,
		Checker:   outside.NewClassifier(nil, database, logger),
		Headings:  h.headings,
		Jobs:      h.jobs,
		Live:      h.live,
		Now: func() time.Time {
			h.clock.Lock()
			defer h.clock.Unlock()
			return h.now
		},
		LiveCheckEvery: liveCheckInTests,
	})
	require.NoError(t, err)
	return h
}

func (h *harness) do(method, path, body string, cookie *http.Cookie, headers ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		request.AddCookie(cookie)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	recorder := httptest.NewRecorder()
	h.handler.ServeHTTP(recorder, request)
	return recorder
}

func (h *harness) setFirstPassword() *http.Cookie {
	h.t.Helper()
	response := h.do(http.MethodPut, "/api/password", `{"new_password":"`+firstPassword+`"}`, nil)
	require.Equal(h.t, http.StatusOK, response.Code, response.Body.String())
	return sessionCookie(h.t, response)
}

func (h *harness) signIn(password string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(http.MethodPost, "/api/session", `{"password":"`+password+`"}`, nil)
}

func (h *harness) signedIn(cookie *http.Cookie) bool {
	h.t.Helper()
	response := h.do(http.MethodGet, "/api/session", "", cookie)
	require.Equal(h.t, http.StatusOK, response.Code)
	return readStatus(h.t, response).SignedIn
}

type statusBody struct {
	PasswordSet bool `json:"password_set"`
	SignedIn    bool `json:"signed_in"`
}

func readStatus(t *testing.T, response *httptest.ResponseRecorder) statusBody {
	t.Helper()
	var body statusBody
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body), response.Body.String())
	return body
}

type errorBody struct {
	Error struct {
		Code              string `json:"code"`
		Message           string `json:"message"`
		RetryAfterSeconds int    `json:"retry_after_seconds"`
	} `json:"error"`
}

func readError(t *testing.T, response *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body), response.Body.String())
	require.NotEmpty(t, body.Error.Message)
	return body
}

func requireError(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	require.Equal(t, status, response.Code, response.Body.String())
	assert.Equal(t, code, readError(t, response).Error.Code)
}

func sessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == "jamjar_session" {
			return cookie
		}
	}
	require.Fail(t, "no jamjar_session cookie in the response")
	return nil
}

func TestHealthzAnswersOkWhenTheDatabaseResponds(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	response := h.do(http.MethodGet, "/healthz", "", nil)

	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "ok\n", response.Body.String())
}

func TestHealthzAnswersAnErrorWhenTheDatabaseDoesNot(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	require.NoError(t, h.store.Close())

	response := h.do(http.MethodGet, "/healthz", "", nil)

	assert.Equal(t, http.StatusServiceUnavailable, response.Code)
	assert.Equal(t, "database unavailable\n", response.Body.String())
}

func TestHealthzRefusesOtherMethods(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	response := h.do(http.MethodPost, "/healthz", "", nil)

	assert.Equal(t, http.StatusMethodNotAllowed, response.Code)
}

func TestAFreshInstallHasNoPasswordAndNobodySignedIn(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	response := h.do(http.MethodGet, "/api/session", "", nil)

	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, statusBody{PasswordSet: false, SignedIn: false}, readStatus(t, response))
}

func TestTheFirstVisitorSetsThePasswordAndIsSignedIn(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	response := h.do(http.MethodPut, "/api/password", `{"new_password":"`+firstPassword+`"}`, nil)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.Equal(t, statusBody{PasswordSet: true, SignedIn: true}, readStatus(t, response))
	cookie := sessionCookie(t, response)
	assert.True(t, cookie.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	assert.Equal(t, "/", cookie.Path)
	assert.Equal(t, 24*60*60, cookie.MaxAge)
	assert.False(t, cookie.Secure)
	assert.True(t, h.signedIn(cookie))
}

func TestTheCookieIsHTTPSOnlyWhenThePublicAddressIsHTTPS(t *testing.T) {
	h := newHarness(t, "https://jamjar.example.com")

	cookie := h.setFirstPassword()

	assert.True(t, cookie.Secure)
}

func TestTheDatabaseHoldsOnlyAScrambleOfTheSessionNumber(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	_, found, err := h.store.FindSession(context.Background(), cookie.Value)

	require.NoError(t, err)
	assert.False(t, found)
}

func TestAPasswordOfTheWrongLengthIsRefused(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	tooShort := h.do(http.MethodPut, "/api/password", `{"new_password":"fourteen chars"}`, nil)
	tooLong := h.do(http.MethodPut, "/api/password", `{"new_password":"`+strings.Repeat("a", 257)+`"}`, nil)

	requireError(t, tooShort, http.StatusBadRequest, "password_too_short")
	requireError(t, tooLong, http.StatusBadRequest, "password_too_long")
	assert.False(t, readStatus(t, h.do(http.MethodGet, "/api/session", "", nil)).PasswordSet)
}

func TestOnceAPasswordIsSetAStrangerCannotSetAnother(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	h.setFirstPassword()

	response := h.do(http.MethodPut, "/api/password", `{"new_password":"`+secondPassword+`"}`, nil)

	requireError(t, response, http.StatusUnauthorized, "not_signed_in")
	assert.Equal(t, http.StatusOK, h.signIn(firstPassword).Code)
}

func TestSignInBeforeAnyPasswordIsSetIsRefused(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	requireError(t, h.signIn(firstPassword), http.StatusBadRequest, "invalid_request")
}

func TestSignInAcceptsOnlyTheRightPassword(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	h.setFirstPassword()

	wrong := h.signIn(secondPassword)
	right := h.signIn(firstPassword)

	requireError(t, wrong, http.StatusUnauthorized, "wrong_password")
	assert.Empty(t, wrong.Result().Cookies())
	require.Equal(t, http.StatusOK, right.Code, right.Body.String())
	assert.Equal(t, statusBody{PasswordSet: true, SignedIn: true}, readStatus(t, right))
	assert.True(t, h.signedIn(sessionCookie(t, right)))
}

func TestTenWrongGuessesPauseSignInForEveryoneUntilFiveMinutesPass(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	h.setFirstPassword()
	for range 10 {
		requireError(t, h.signIn(secondPassword), http.StatusUnauthorized, "wrong_password")
	}

	h.now = h.now.Add(time.Minute)
	paused := h.signIn(firstPassword)

	requireError(t, paused, http.StatusTooManyRequests, "too_many_attempts")
	assert.Equal(t, 240, readError(t, paused).Error.RetryAfterSeconds)
	assert.Equal(t, "240", paused.Header().Get("Retry-After"))

	h.now = h.now.Add(4 * time.Minute)
	assert.Equal(t, http.StatusOK, h.signIn(firstPassword).Code)
}

func TestSigningOutEndsTheSession(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	response := h.do(http.MethodDelete, "/api/session", "", cookie)

	assert.Equal(t, http.StatusNoContent, response.Code)
	assert.Negative(t, sessionCookie(t, response).MaxAge)
	assert.False(t, h.signedIn(cookie))
}

func TestASessionEndsTwentyFourHoursAfterSignInEvenWhenUsed(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	h.now = h.now.Add(23*time.Hour + 59*time.Minute)
	assert.True(t, h.signedIn(cookie))

	h.now = h.now.Add(time.Minute)
	assert.False(t, h.signedIn(cookie))
}

func TestChangingThePasswordNeedsTheCurrentOne(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	response := h.do(http.MethodPut, "/api/password", `{"current_password":"`+secondPassword+`","new_password":"`+secondPassword+`"}`, cookie)

	requireError(t, response, http.StatusUnauthorized, "wrong_password")
	assert.Equal(t, http.StatusOK, h.signIn(firstPassword).Code)
}

func TestChangingThePasswordEndsEveryOtherSession(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	thisDevice := h.setFirstPassword()
	otherDevice := sessionCookie(t, h.signIn(firstPassword))

	response := h.do(http.MethodPut, "/api/password", `{"current_password":"`+firstPassword+`","new_password":"`+secondPassword+`"}`, thisDevice)

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	assert.True(t, h.signedIn(thisDevice))
	assert.False(t, h.signedIn(otherDevice))
	requireError(t, h.signIn(firstPassword), http.StatusUnauthorized, "wrong_password")
	assert.Equal(t, http.StatusOK, h.signIn(secondPassword).Code)
}

func TestEveryOtherAddressUnderAPINeedsASession(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()

	withoutSession := h.do(http.MethodGet, "/api/anything", "", nil)
	withSession := h.do(http.MethodGet, "/api/anything", "", cookie)

	requireError(t, withoutSession, http.StatusUnauthorized, "not_signed_in")
	requireError(t, withSession, http.StatusNotFound, "not_found")
}

func TestRequestsFromOtherWebsitesAreRefused(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.setFirstPassword()
	body := `{"password":"` + firstPassword + `"}`

	markedCrossSite := h.do(http.MethodPost, "/api/session", body, nil, "Sec-Fetch-Site", "cross-site", "Origin", "http://localhost:8080")
	fromAnotherOrigin := h.do(http.MethodDelete, "/api/session", "", cookie, "Origin", "https://elsewhere.example")
	reboundName := h.do(http.MethodPost, "/api/session", body, nil, "Sec-Fetch-Site", "same-origin", "Origin", "http://elsewhere.example:8080")
	fromOwnPage := h.do(http.MethodPost, "/api/session", body, nil, "Sec-Fetch-Site", "same-origin", "Origin", "http://localhost:8080")

	requireError(t, markedCrossSite, http.StatusForbidden, "cross_site_request")
	requireError(t, fromAnotherOrigin, http.StatusForbidden, "cross_site_request")
	requireError(t, reboundName, http.StatusForbidden, "cross_site_request")
	assert.True(t, h.signedIn(cookie))
	assert.Equal(t, http.StatusOK, fromOwnPage.Code, fromOwnPage.Body.String())
}

func TestMalformedRequestBodiesAreRefused(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	h.setFirstPassword()

	for name, body := range map[string]string{
		"not json":      `password`,
		"unknown field": `{"password":"` + firstPassword + `","remember":true}`,
		"two values":    `{"password":"` + firstPassword + `"}{}`,
		"over 64 KB":    `{"password":"` + strings.Repeat("a", 64*1024) + `"}`,
	} {
		response := h.do(http.MethodPost, "/api/session", body, nil)
		require.Equal(t, http.StatusBadRequest, response.Code, name)
		assert.Equal(t, "invalid_request", readError(t, response).Error.Code, name)
	}
}

func TestAFailingDatabaseGivesAnInternalErrorWithoutItsCause(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	require.NoError(t, h.store.Close())

	response := h.do(http.MethodGet, "/api/session", "", nil)

	requireError(t, response, http.StatusInternalServerError, "internal_error")
	assert.NotContains(t, response.Body.String(), "closed")
}

func TestParsePublicURLAcceptsOnlyAPlainWebAddress(t *testing.T) {
	for _, good := range []string{"http://localhost:8080", "https://jamjar.example.com", "https://jamjar.example.com/"} {
		_, err := ParsePublicURL(good)
		assert.NoError(t, err, good)
	}
	for _, bad := range []string{"", "localhost:8080", "ftp://jamjar.example.com", "https://", "https://jamjar.example.com/app", "https://jamjar.example.com?x=1", "https://user@jamjar.example.com"} {
		_, err := ParsePublicURL(bad)
		assert.Error(t, err, bad)
	}
}
