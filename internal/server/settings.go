package server

import (
	"net/http"
	"slices"

	"github.com/aaronburt/jamjar/internal/llm"
)

const defaultModelSetting = "default_model"

type settingsJSON struct {
	DefaultModel string `json:"default_model"`
}

type settingsEnvelope struct {
	Settings settingsJSON `json:"settings"`
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	model, _, err := s.store.Setting(r.Context(), defaultModelSetting)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, settingsEnvelope{Settings: settingsJSON{DefaultModel: model}})
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	var request struct {
		DefaultModel string `json:"default_model"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	provider, _, ok := llm.SplitModel(request.DefaultModel)
	if !ok {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "default_model must be named provider/model.")
		return
	}
	if !slices.Contains(s.providers, provider) {
		s.writeError(w, r, http.StatusBadRequest, "provider_not_configured", "This provider has no key in the settings file.")
		return
	}
	if err := s.store.SetSetting(r.Context(), defaultModelSetting, request.DefaultModel, s.now()); err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, settingsEnvelope{Settings: settingsJSON{DefaultModel: request.DefaultModel}})
}
