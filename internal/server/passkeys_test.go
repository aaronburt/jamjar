package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/passkeys/passkeytest"
)

const localAddress = "http://localhost:8080"

func (h *harness) addPasskey(cookie *http.Cookie) *passkeytest.Device {
	h.t.Helper()
	device := passkeytest.NewDevice(h.t, localAddress, "localhost")
	options := h.do(http.MethodPost, "/api/passkeys/options", `{"current_password":"`+firstPassword+`"}`, cookie)
	require.Equal(h.t, http.StatusOK, options.Code, options.Body.String())
	added := h.do(http.MethodPost, "/api/passkeys", `{"name":" Laptop ","credential":`+device.Create(h.t, options.Body.Bytes())+`}`, cookie)
	require.Equal(h.t, http.StatusCreated, added.Code, added.Body.String())
	return device
}

func (h *harness) passkeyAnswer(device *passkeytest.Device) string {
	h.t.Helper()
	options := h.do(http.MethodPost, "/api/session/passkey/options", "", nil)
	require.Equal(h.t, http.StatusOK, options.Code, options.Body.String())
	return `{"credential":` + device.Use(h.t, options.Body.Bytes()) + `}`
}

type passkeysBody struct {
	Available bool `json:"available"`
	Passkeys  []struct {
		ID         string     `json:"id"`
		Name       string     `json:"name"`
		CreatedAt  time.Time  `json:"created_at"`
		LastUsedAt *time.Time `json:"last_used_at"`
	} `json:"passkeys"`
}

func (h *harness) passkeys(cookie *http.Cookie) passkeysBody {
	h.t.Helper()
	response := h.do(http.MethodGet, "/api/passkeys", "", cookie)
	require.Equal(h.t, http.StatusOK, response.Code)
	var body passkeysBody
	require.NoError(h.t, json.Unmarshal(response.Body.Bytes(), &body))
	return body
}

type sessionsBody struct {
	Sessions []struct {
		ID        string `json:"id"`
		UserAgent string `json:"user_agent"`
		Current   bool   `json:"current"`
	} `json:"sessions"`
}

func (h *harness) sessions(cookie *http.Cookie) sessionsBody {
	h.t.Helper()
	response := h.do(http.MethodGet, "/api/sessions", "", cookie)
	require.Equal(h.t, http.StatusOK, response.Code)
	var body sessionsBody
	require.NoError(h.t, json.Unmarshal(response.Body.Bytes(), &body))
	return body
}

func TestAPasskeySignsInByItselfAndIsListed(t *testing.T) {
	h := newHarness(t, localAddress)
	cookie := h.setFirstPassword()
	assert.NotContains(t, h.do(http.MethodGet, "/api/session", "", nil).Body.String(), `"passkey_set":true`)
	device := h.addPasskey(cookie)

	signedIn := h.do(http.MethodPost, "/api/session/passkey", h.passkeyAnswer(device), nil)

	require.Equal(t, http.StatusOK, signedIn.Code, signedIn.Body.String())
	assert.True(t, h.signedIn(sessionCookie(t, signedIn)))
	assert.JSONEq(t, `{"password_set":true,"signed_in":false,"passkey_set":true}`, h.do(http.MethodGet, "/api/session", "", nil).Body.String())
	kept := h.passkeys(cookie)
	assert.True(t, kept.Available)
	require.Len(t, kept.Passkeys, 1)
	assert.Equal(t, "Laptop", kept.Passkeys[0].Name)
	assert.NotNil(t, kept.Passkeys[0].LastUsedAt)
}

func TestAddingAPasskeyNeedsASessionAndThePassword(t *testing.T) {
	h := newHarness(t, localAddress)
	cookie := h.setFirstPassword()

	requireError(t, h.do(http.MethodPost, "/api/passkeys/options", `{"current_password":"`+firstPassword+`"}`, nil), http.StatusUnauthorized, "not_signed_in")
	requireError(t, h.do(http.MethodPost, "/api/passkeys/options", `{"current_password":"wrong"}`, cookie), http.StatusUnauthorized, "wrong_password")
	requireError(t, h.do(http.MethodPost, "/api/passkeys", `{"name":"Laptop","credential":{}}`, nil), http.StatusUnauthorized, "not_signed_in")
}

func TestWrongPasswordsWhileAddingAPasskeyCountTowardsThePause(t *testing.T) {
	h := newHarness(t, localAddress)
	cookie := h.setFirstPassword()
	device := h.addPasskey(cookie)
	for range 10 {
		h.do(http.MethodPost, "/api/passkeys/options", `{"current_password":"wrong"}`, cookie)
	}

	requireError(t, h.signIn(firstPassword), http.StatusTooManyRequests, "too_many_attempts")
	assert.Equal(t, http.StatusOK, h.do(http.MethodPost, "/api/session/passkey", h.passkeyAnswer(device), nil).Code)
}

func TestAPasskeyNeedsAName(t *testing.T) {
	h := newHarness(t, localAddress)
	cookie := h.setFirstPassword()

	requireError(t, h.do(http.MethodPost, "/api/passkeys", `{"name":"  ","credential":{}}`, cookie), http.StatusBadRequest, "invalid_request")
}

func TestARemovedPasskeyNoLongerSignsIn(t *testing.T) {
	h := newHarness(t, localAddress)
	cookie := h.setFirstPassword()
	device := h.addPasskey(cookie)
	before := sessionCookie(t, h.do(http.MethodPost, "/api/session/passkey", h.passkeyAnswer(device), nil))
	answer := h.passkeyAnswer(device)

	assert.Equal(t, http.StatusNoContent, h.do(http.MethodDelete, "/api/passkeys/"+device.ID(), "", cookie).Code)
	requireError(t, h.do(http.MethodDelete, "/api/passkeys/"+device.ID(), "", cookie), http.StatusNotFound, "not_found")

	requireError(t, h.do(http.MethodPost, "/api/session/passkey", answer, nil), http.StatusUnauthorized, "passkey_refused")
	assert.True(t, h.signedIn(before))
	assert.Empty(t, h.passkeys(cookie).Passkeys)
}

func TestAUsedPasskeyAnswerDoesNotSignInAgain(t *testing.T) {
	h := newHarness(t, localAddress)
	device := h.addPasskey(h.setFirstPassword())
	answer := h.passkeyAnswer(device)
	require.Equal(t, http.StatusOK, h.do(http.MethodPost, "/api/session/passkey", answer, nil).Code)

	requireError(t, h.do(http.MethodPost, "/api/session/passkey", answer, nil), http.StatusBadRequest, "passkey_expired")
}

func TestChangingThePasswordKeepsPasskeys(t *testing.T) {
	h := newHarness(t, localAddress)
	cookie := h.setFirstPassword()
	device := h.addPasskey(cookie)

	changed := h.do(http.MethodPut, "/api/password", `{"current_password":"`+firstPassword+`","new_password":"`+secondPassword+`"}`, cookie)

	require.Equal(t, http.StatusOK, changed.Code)
	assert.Equal(t, http.StatusOK, h.do(http.MethodPost, "/api/session/passkey", h.passkeyAnswer(device), nil).Code)
}

func TestPasskeysAreUnavailableAtABareAddress(t *testing.T) {
	h := newHarness(t, "http://192.168.1.20:8080")
	cookie := h.setFirstPassword()

	assert.False(t, h.passkeys(cookie).Available)
	requireError(t, h.do(http.MethodPost, "/api/passkeys/options", `{"current_password":"`+firstPassword+`"}`, cookie), http.StatusBadRequest, "passkeys_unavailable")
	requireError(t, h.do(http.MethodPost, "/api/session/passkey/options", "", nil), http.StatusBadRequest, "passkeys_unavailable")
}

func TestSignedInDevicesAreListedAndEnded(t *testing.T) {
	h := newHarness(t, localAddress)
	thisDevice := h.setFirstPassword()
	h.now = h.now.Add(time.Hour)
	otherDevice := sessionCookie(t, h.do(http.MethodPost, "/api/session", `{"password":"`+firstPassword+`"}`, nil, "User-Agent", "another browser"))

	listed := h.sessions(thisDevice).Sessions
	require.Len(t, listed, 2)
	assert.Equal(t, "another browser", listed[0].UserAgent)
	assert.False(t, listed[0].Current)
	assert.True(t, listed[1].Current)
	ended := h.do(http.MethodDelete, "/api/sessions/"+listed[0].ID, "", thisDevice)

	assert.Equal(t, http.StatusNoContent, ended.Code)
	requireError(t, h.do(http.MethodGet, "/api/jobs", "", otherDevice), http.StatusUnauthorized, "not_signed_in")
	assert.True(t, h.signedIn(thisDevice))
	assert.Len(t, h.sessions(thisDevice).Sessions, 1)
}
