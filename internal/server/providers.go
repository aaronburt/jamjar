package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/providers"
	"github.com/aaronburt/jamjar/internal/thinking"
)

const (
	modelListTimeout = 20 * time.Second
	providerOff      = "This provider is not turned on in Settings."
)

type ModelLister interface {
	Providers() []string
	Models(ctx context.Context, provider string) ([]string, error)
	Thinking(ctx context.Context, model string) (thinking.Choice, error)
}

type ProviderKeeper interface {
	List() []providers.Provider
	Save(ctx context.Context, id, value string) error
	Remove(ctx context.Context, id string) error
}

type providerJSON struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Needs   string `json:"needs"`
	State   string `json:"state"`
	Address string `json:"address,omitempty"`
}

func (s *server) getProviders(w http.ResponseWriter, r *http.Request) {
	s.writeProviders(w, r)
}

func (s *server) writeProviders(w http.ResponseWriter, r *http.Request) {
	listed := []providerJSON{}
	for _, provider := range s.providers.List() {
		needs := "key"
		if llm.NeedsAddress(provider.ID) {
			needs = "address"
		}
		listed = append(listed, providerJSON{ID: provider.ID, Name: llm.DisplayName(provider.ID), Needs: needs, State: provider.State, Address: provider.Address})
	}
	slices.SortFunc(listed, func(a, b providerJSON) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	s.writeJSON(w, r, http.StatusOK, struct {
		Providers []providerJSON `json:"providers"`
	}{listed})
}

func (s *server) putProvider(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Value string `json:"value"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	s.answerProviderChange(w, r, s.providers.Save(r.Context(), r.PathValue("provider"), request.Value))
}

func (s *server) deleteProvider(w http.ResponseWriter, r *http.Request) {
	s.answerProviderChange(w, r, s.providers.Remove(r.Context(), r.PathValue("provider")))
}

func (s *server) answerProviderChange(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, providers.ErrUnknown):
		s.writeError(w, r, http.StatusNotFound, "provider_unknown", "JamJar does not support this provider.")
	case errors.Is(err, providers.ErrValue):
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "A key has no spaces in it, and an address starts with http:// or https://.")
	case err != nil:
		s.writeInternalError(w, r, err)
	default:
		s.writeProviders(w, r)
	}
}

func (s *server) getProviderModels(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if !slices.Contains(s.models.Providers(), provider) {
		s.writeError(w, r, http.StatusNotFound, "provider_not_configured", providerOff)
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
