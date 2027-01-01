package server

import (
	"net/http"
	"time"

	"github.com/aaronburt/jamjar/internal/store"
)

type sessionJSON struct {
	ID         string    `json:"id"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

func (s *server) getSessions(w http.ResponseWriter, r *http.Request, current store.Session) {
	sessions, err := s.store.Sessions(r.Context(), s.now())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	answer := make([]sessionJSON, len(sessions))
	for i, session := range sessions {
		answer[i] = sessionJSON{
			ID:         session.IDHash,
			UserAgent:  session.UserAgent,
			CreatedAt:  session.CreatedAt,
			LastUsedAt: session.LastUsedAt,
			ExpiresAt:  session.ExpiresAt,
			Current:    session.IDHash == current.IDHash,
		}
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"sessions": answer})
}

func (s *server) deleteOtherSession(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSession(r.Context(), r.PathValue("id")); err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
