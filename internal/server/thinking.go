package server

import (
	"context"
	"net/http"
	"slices"

	"github.com/aaronburt/jamjar/internal/thinking"
)

func (s *server) getThinking(w http.ResponseWriter, r *http.Request) {
	model := r.URL.Query().Get("model")
	if !s.modelIsUsable(w, r, "model", model) {
		return
	}
	choice := s.thinkingChoice(r, model)
	s.writeJSON(w, r, http.StatusOK, struct {
		Levels  []string `json:"levels"`
		Default string   `json:"default"`
	}{append([]string{}, choice.Levels...), choice.Default})
}

func (s *server) thinkingChoice(r *http.Request, model string) thinking.Choice {
	ctx, cancel := context.WithTimeout(r.Context(), modelListTimeout)
	defer cancel()
	choice, err := s.models.Thinking(ctx, model)
	if err != nil {
		s.logger.WarnContext(r.Context(), "the provider did not say how its models think, so the packed list was used", "model", model, "error", err)
	}
	return choice
}

func (s *server) thinkingFor(w http.ResponseWriter, r *http.Request, model string, asked *string, before string) (level string, ok bool) {
	level = before
	if asked != nil {
		level = *asked
	}
	if level == "" || slices.Contains(s.thinkingChoice(r, model).Levels, level) {
		return level, true
	}
	if asked == nil {
		return "", true
	}
	s.writeError(w, r, http.StatusBadRequest, "invalid_request", "This model does not take that thinking level.")
	return "", false
}
