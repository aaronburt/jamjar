package server

import (
	"net/http"
	"slices"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
)

const (
	defaultModelSetting = "default_model"
	switchOn            = "on"
)

type settingsJSON struct {
	DefaultModel         string `json:"default_model"`
	ClassifierModel      string `json:"classifier_model"`
	ClassifierStrictness string `json:"classifier_strictness"`
	WebAccess            bool   `json:"web_access"`
}

type settingsEnvelope struct {
	Settings settingsJSON `json:"settings"`
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	s.writeSettings(w, r)
}

func (s *server) writeSettings(w http.ResponseWriter, r *http.Request) {
	stored := map[string]string{outside.StrictnessSetting: outside.Balanced}
	for _, key := range []string{defaultModelSetting, outside.ModelSetting, outside.StrictnessSetting, outside.SwitchSetting} {
		value, set, err := s.store.Setting(r.Context(), key)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		if set {
			stored[key] = value
		}
	}
	s.writeJSON(w, r, http.StatusOK, settingsEnvelope{Settings: settingsJSON{
		DefaultModel:         stored[defaultModelSetting],
		ClassifierModel:      stored[outside.ModelSetting],
		ClassifierStrictness: stored[outside.StrictnessSetting],
		WebAccess:            stored[outside.SwitchSetting] != outside.SwitchOff,
	}})
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	var request struct {
		DefaultModel         *string `json:"default_model"`
		ClassifierModel      *string `json:"classifier_model"`
		ClassifierStrictness *string `json:"classifier_strictness"`
		WebAccess            *bool   `json:"web_access"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	changes := map[string]string{}
	for _, chosen := range []struct {
		setting string
		model   *string
	}{{defaultModelSetting, request.DefaultModel}, {outside.ModelSetting, request.ClassifierModel}} {
		if chosen.model == nil {
			continue
		}
		provider, _, ok := llm.SplitModel(*chosen.model)
		if !ok {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", chosen.setting+" must be named provider/model.")
			return
		}
		if !slices.Contains(s.models.Providers(), provider) {
			s.writeError(w, r, http.StatusBadRequest, "provider_not_configured", providerOff)
			return
		}
		changes[chosen.setting] = *chosen.model
	}
	if request.ClassifierStrictness != nil {
		if !outside.IsStrictness(*request.ClassifierStrictness) {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", "classifier_strictness must be lenient, balanced or strict.")
			return
		}
		changes[outside.StrictnessSetting] = *request.ClassifierStrictness
	}
	if request.WebAccess != nil {
		changes[outside.SwitchSetting] = outside.SwitchOff
		if *request.WebAccess {
			changes[outside.SwitchSetting] = switchOn
		}
	}
	if len(changes) == 0 {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "No setting was given.")
		return
	}
	for key, value := range changes {
		if err := s.store.SetSetting(r.Context(), key, value, s.now()); err != nil {
			s.writeInternalError(w, r, err)
			return
		}
	}
	s.writeSettings(w, r)
}
