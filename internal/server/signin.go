package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/aaronburt/jamjar/internal/auth"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	sessionCookieName    = "jamjar_session"
	sessionLifetime      = 24 * time.Hour
	lastUsedResolution   = time.Minute
	maxStoredUserAgent   = 256
	notSignedInMessage   = "Sign in first."
	wrongPasswordMessage = "That password is not right."
)

type sessionStatus struct {
	PasswordSet bool `json:"password_set"`
	SignedIn    bool `json:"signed_in"`
	PasskeySet  bool `json:"passkey_set"`
}

func (s *server) getSession(w http.ResponseWriter, r *http.Request) {
	_, passwordSet, err := s.store.OwnerPasswordHash(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	_, signedIn, err := s.currentSession(r)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeSessionStatus(w, r, passwordSet, signedIn)
}

func (s *server) writeSessionStatus(w http.ResponseWriter, r *http.Request, passwordSet, signedIn bool) {
	kept, err := s.store.Passkeys(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, sessionStatus{
		PasswordSet: passwordSet,
		SignedIn:    signedIn,
		PasskeySet:  s.passkeys.Available() && len(kept) > 0,
	})
}

func (s *server) postSession(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Password string `json:"password"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	s.passwordMu.Lock()
	defer s.passwordMu.Unlock()

	hash, passwordSet, err := s.store.OwnerPasswordHash(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !passwordSet {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "No password has been set yet.")
		return
	}
	if !s.passwordAccepted(w, r, hash, request.Password) {
		return
	}
	s.startSession(w, r)
}

func (s *server) deleteSession(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if idHash, ok := auth.SessionIDHash(cookie.Value); ok {
			if err := s.store.DeleteSession(r.Context(), idHash); err != nil {
				s.writeInternalError(w, r, err)
				return
			}
		}
	}
	http.SetCookie(w, s.sessionCookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) putPassword(w http.ResponseWriter, r *http.Request) {
	var request struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	s.passwordMu.Lock()
	defer s.passwordMu.Unlock()

	currentHash, passwordSet, err := s.store.OwnerPasswordHash(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !passwordSet {
		s.setFirstPassword(w, r, request.NewPassword)
		return
	}

	session, signedIn, err := s.currentSession(r)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !signedIn {
		s.writeError(w, r, http.StatusUnauthorized, "not_signed_in", notSignedInMessage)
		return
	}
	if !s.passwordAccepted(w, r, currentHash, request.CurrentPassword) {
		return
	}
	newHash, ok := s.hashNewPassword(w, r, request.NewPassword)
	if !ok {
		return
	}
	if err := s.store.ReplaceOwnerPassword(r.Context(), newHash, s.now()); err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if err := s.store.DeleteOtherSessions(r.Context(), session.IDHash); err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeSessionStatus(w, r, true, true)
}

func (s *server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return s.withSession(func(w http.ResponseWriter, r *http.Request, _ store.Session) { next(w, r) })
}

func (s *server) withSession(next func(http.ResponseWriter, *http.Request, store.Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if session, signedIn := s.sessionOrRefusal(w, r); signedIn {
			next(w, r, session)
		}
	}
}

func (s *server) sessionOrRefusal(w http.ResponseWriter, r *http.Request) (store.Session, bool) {
	session, signedIn, err := s.currentSession(r)
	if err != nil {
		s.writeInternalError(w, r, err)
		return store.Session{}, false
	}
	if !signedIn {
		s.writeError(w, r, http.StatusUnauthorized, "not_signed_in", notSignedInMessage)
		return store.Session{}, false
	}
	return session, true
}

func (s *server) notFound(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, http.StatusNotFound, "not_found", "There is nothing at this address.")
}

func (s *server) setFirstPassword(w http.ResponseWriter, r *http.Request, password string) {
	hash, ok := s.hashNewPassword(w, r, password)
	if !ok {
		return
	}
	created, err := s.store.CreateOwnerPassword(r.Context(), hash, s.now())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !created {
		s.writeInternalError(w, r, errors.New("a password was set while the first one was being created"))
		return
	}
	s.logger.InfoContext(r.Context(), "owner password set for the first time")
	s.startSession(w, r)
}

func (s *server) hashNewPassword(w http.ResponseWriter, r *http.Request, password string) (string, bool) {
	switch err := auth.CheckPasswordLength(password); {
	case errors.Is(err, auth.ErrPasswordTooShort):
		s.writeError(w, r, http.StatusBadRequest, "password_too_short",
			fmt.Sprintf("The password must be at least %d characters.", auth.MinPasswordLength))
		return "", false
	case errors.Is(err, auth.ErrPasswordTooLong):
		s.writeError(w, r, http.StatusBadRequest, "password_too_long",
			fmt.Sprintf("The password must be at most %d characters.", auth.MaxPasswordLength))
		return "", false
	case err != nil:
		s.writeInternalError(w, r, err)
		return "", false
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		s.writeInternalError(w, r, err)
		return "", false
	}
	return hash, true
}

func (s *server) passwordAccepted(w http.ResponseWriter, r *http.Request, hash, password string) bool {
	if blocked, wait := s.limiter.Blocked(); blocked {
		seconds := int(math.Ceil(wait.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		s.writeJSON(w, r, http.StatusTooManyRequests, errorResponse{Error: errorDetail{
			Code:              "too_many_attempts",
			Message:           "Too many wrong passwords. Try again later.",
			RetryAfterSeconds: seconds,
		}})
		return false
	}
	matches, err := auth.VerifyPassword(hash, password)
	if err != nil {
		s.writeInternalError(w, r, err)
		return false
	}
	if !matches {
		s.limiter.RecordFailure()
		s.logger.WarnContext(r.Context(), "wrong password", "path", r.URL.Path)
		s.writeError(w, r, http.StatusUnauthorized, "wrong_password", wrongPasswordMessage)
		return false
	}
	return true
}

func (s *server) startSession(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	if err := s.store.DeleteExpiredSessions(r.Context(), now); err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	token, idHash, err := auth.NewSessionToken()
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	userAgent := []rune(r.UserAgent())
	if len(userAgent) > maxStoredUserAgent {
		userAgent = userAgent[:maxStoredUserAgent]
	}
	session := store.Session{
		IDHash:     idHash,
		CreatedAt:  now,
		LastUsedAt: now,
		ExpiresAt:  now.Add(sessionLifetime),
		UserAgent:  string(userAgent),
	}
	if err := s.store.CreateSession(r.Context(), session); err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	http.SetCookie(w, s.sessionCookie(token, int(sessionLifetime/time.Second)))
	s.writeSessionStatus(w, r, true, true)
}

func (s *server) sessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.secureCookie,
		SameSite: http.SameSiteStrictMode,
	}
}

func (s *server) currentSession(r *http.Request) (store.Session, bool, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return store.Session{}, false, nil
	}
	idHash, ok := auth.SessionIDHash(cookie.Value)
	if !ok {
		return store.Session{}, false, nil
	}
	session, holds, err := s.findSession(r.Context(), idHash)
	if err != nil || !holds {
		return store.Session{}, false, err
	}
	if now := s.now(); now.Sub(session.LastUsedAt) >= lastUsedResolution {
		if err := s.store.TouchSession(r.Context(), idHash, now); err != nil {
			return store.Session{}, false, err
		}
		session.LastUsedAt = now
	}
	return session, true, nil
}

func (s *server) findSession(ctx context.Context, idHash string) (store.Session, bool, error) {
	session, found, err := s.store.FindSession(ctx, idHash)
	if err != nil || !found {
		return store.Session{}, false, err
	}
	if !s.now().Before(session.ExpiresAt) {
		return store.Session{}, false, s.store.DeleteSession(ctx, idHash)
	}
	return session, true, nil
}
