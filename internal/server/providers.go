package server

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/aaronburt/jamjar/internal/llm"
)

const modelListTimeout = 20 * time.Second

type ModelLister interface {
	Providers() []string
	Models(ctx context.Context, provider string) ([]string, error)
}

type providerJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *server) getProviders(w http.ResponseWriter, r *http.Request) {
	providers := []providerJSON{}
	for _, id := range s.models.Providers() {
		providers = append(providers, providerJSON{ID: id, Name: llm.DisplayName(id)})
	}
	s.writeJSON(w, r, http.StatusOK, struct {
		Providers []providerJSON `json:"providers"`
	}{providers})
}

func (s *server) getProviderModels(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if !slices.Contains(s.models.Providers(), provider) {
		s.writeError(w, r, http.StatusNotFound, "provider_not_configured", "This provider has no key in the settings file.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), modelListTimeout)
	defer cancel()
	models, err := s.models.Models(ctx, provider)
	if err != nil {
		s.logger.WarnContext(r.Context(), "listing models failed", "provider", provider, "error", err)
		s.writeError(w, r, http.StatusBadGateway, "models_unavailable", "This provider did not give its list of models.")
		return
	}
	s.writeJSON(w, r, http.StatusOK, struct {
		Models []string `json:"models"`
	}{append([]string{}, models...)})
}
