package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aaronburt/jamjar/internal/passkeys"
	"github.com/aaronburt/jamjar/internal/store"
)

const maxPasskeyName = 100

type passkeyJSON struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func toPasskeyJSON(passkey store.Passkey) passkeyJSON {
	return passkeyJSON{ID: passkey.ID, Name: passkey.Name, CreatedAt: passkey.CreatedAt, LastUsedAt: passkey.LastUsedAt}
}

func (s *server) getPasskeys(w http.ResponseWriter, r *http.Request) {
	kept, err := s.store.Passkeys(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	answer := make([]passkeyJSON, len(kept))
	for i, passkey := range kept {
		answer[i] = toPasskeyJSON(passkey)
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"available": s.passkeys.Available(), "passkeys": answer})
}

func (s *server) postPasskeyOptions(w http.ResponseWriter, r *http.Request, session store.Session) {
	var request struct {
		CurrentPassword string `json:"current_password"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	if !s.passkeys.Available() {
		s.refusePasskey(w, r, passkeys.ErrUnavailable)
		return
	}
	if !s.currentPasswordAccepted(w, r, request.CurrentPassword) {
		return
	}
	options, err := s.passkeys.BeginAdding(r.Context(), session.IDHash)
	if err != nil {
		s.refusePasskey(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, options)
}

func (s *server) currentPasswordAccepted(w http.ResponseWriter, r *http.Request, password string) bool {
	s.passwordMu.Lock()
	defer s.passwordMu.Unlock()

	hash, passwordSet, err := s.store.OwnerPasswordHash(r.Context())
	if err == nil && !passwordSet {
		err = errors.New("somebody is signed in but no password is set")
	}
	if err != nil {
		s.writeInternalError(w, r, err)
		return false
	}
	return s.passwordAccepted(w, r, hash, password)
}

func (s *server) postPasskey(w http.ResponseWriter, r *http.Request, session store.Session) {
	var request struct {
		Name       string          `json:"name"`
		Credential json.RawMessage `json:"credential"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || utf8.RuneCountInString(name) > maxPasskeyName {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("A passkey needs a name of at most %d characters.", maxPasskeyName))
		return
	}
	passkey, err := s.passkeys.Add(r.Context(), session.IDHash, name, request.Credential)
	if err != nil {
		s.refusePasskey(w, r, err)
		return
	}
	s.logger.InfoContext(r.Context(), "passkey added", "name", passkey.Name)
	s.writeJSON(w, r, http.StatusCreated, toPasskeyJSON(passkey))
}

func (s *server) deletePasskey(w http.ResponseWriter, r *http.Request) {
	found, err := s.store.DeletePasskey(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !found {
		s.notFound(w, r)
		return
	}
	s.logger.InfoContext(r.Context(), "passkey removed")
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) postPasskeySignInOptions(w http.ResponseWriter, r *http.Request) {
	options, err := s.passkeys.BeginSigningIn()
	if err != nil {
		s.refusePasskey(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, options)
}

func (s *server) postPasskeySession(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Credential json.RawMessage `json:"credential"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	if err := s.passkeys.SignIn(r.Context(), request.Credential); err != nil {
		s.refusePasskey(w, r, err)
		return
	}
	s.startSession(w, r)
}

func (s *server) refusePasskey(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, passkeys.ErrUnavailable):
		s.writeError(w, r, http.StatusBadRequest, "passkeys_unavailable", "Passkeys need a public address that is https with a domain name, or localhost.")
	case errors.Is(err, passkeys.ErrExpired):
		s.writeError(w, r, http.StatusBadRequest, "passkey_expired", "That passkey request was used already or is too old. Start again.")
	case errors.Is(err, passkeys.ErrRefused), errors.Is(err, passkeys.ErrCopied):
		s.logger.WarnContext(r.Context(), "passkey refused", "error", err, "path", r.URL.Path)
		s.writeError(w, r, http.StatusUnauthorized, "passkey_refused", "That passkey was not accepted.")
	default:
		s.writeInternalError(w, r, err)
	}
}
