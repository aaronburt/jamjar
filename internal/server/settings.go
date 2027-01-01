package server

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
)

const (
	defaultModelSetting = "default_model"
	foldStepsSetting    = "fold_steps"
	switchOn            = "on"
)

type settingsJSON struct {
	DefaultModel         string `json:"default_model"`
	ClassifierModel      string `json:"classifier_model"`
	ClassifierStrictness string `json:"classifier_strictness"`
	WebAccess            bool   `json:"web_access"`
	JobsAtOnce           int    `json:"jobs_at_once"`
	PauseAfter           int    `json:"pause_after"`
	FoldSteps            bool   `json:"fold_steps"`
}

type settingsEnvelope struct {
	Settings settingsJSON `json:"settings"`
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	s.writeSettings(w, r)
}

func (s *server) writeSettings(w http.ResponseWriter, r *http.Request) {
	stored := map[string]string{outside.StrictnessSetting: outside.Balanced}
	for _, key := range []string{defaultModelSetting, outside.ModelSetting, outside.StrictnessSetting, outside.SwitchSetting, foldStepsSetting} {
		value, set, err := s.store.Setting(r.Context(), key)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		if set {
			stored[key] = value
		}
	}
	numbers := map[string]int{}
	for _, limit := range []agent.Limit{agent.JobsAtOnce, agent.PauseAfter} {
		number, err := s.store.NumberSetting(r.Context(), limit.Setting, limit.Start)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		numbers[limit.Setting] = number
	}
	s.writeJSON(w, r, http.StatusOK, settingsEnvelope{Settings: settingsJSON{
		DefaultModel:         stored[defaultModelSetting],
		ClassifierModel:      stored[outside.ModelSetting],
		ClassifierStrictness: stored[outside.StrictnessSetting],
		WebAccess:            stored[outside.SwitchSetting] != outside.SwitchOff,
		JobsAtOnce:           numbers[agent.JobsAtOnce.Setting],
		PauseAfter:           numbers[agent.PauseAfter.Setting],
		FoldSteps:            stored[foldStepsSetting] != outside.SwitchOff,
	}})
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	var request struct {
		DefaultModel         *string `json:"default_model"`
		ClassifierModel      *string `json:"classifier_model"`
		ClassifierStrictness *string `json:"classifier_strictness"`
		WebAccess            *bool   `json:"web_access"`
		JobsAtOnce           *int    `json:"jobs_at_once"`
		PauseAfter           *int    `json:"pause_after"`
		FoldSteps            *bool   `json:"fold_steps"`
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
		if !s.modelIsUsable(w, r, chosen.setting, *chosen.model) {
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
	for _, asked := range []struct {
		setting string
		on      *bool
	}{{outside.SwitchSetting, request.WebAccess}, {foldStepsSetting, request.FoldSteps}} {
		if asked.on == nil {
			continue
		}
		changes[asked.setting] = outside.SwitchOff
		if *asked.on {
			changes[asked.setting] = switchOn
		}
	}
	for _, asked := range []struct {
		limit  agent.Limit
		number *int
	}{{agent.JobsAtOnce, request.JobsAtOnce}, {agent.PauseAfter, request.PauseAfter}} {
		if asked.number == nil {
			continue
		}
		if *asked.number < asked.limit.Least || *asked.number > asked.limit.Most {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("%s must be from %d to %d.", asked.limit.Setting, asked.limit.Least, asked.limit.Most))
			return
		}
		changes[asked.limit.Setting] = strconv.Itoa(*asked.number)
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
	if request.JobsAtOnce != nil {
		s.jobs.Wake()
	}
	s.writeSettings(w, r)
}

func (s *server) modelIsUsable(w http.ResponseWriter, r *http.Request, field, name string) bool {
	provider, _, ok := llm.SplitModel(name)
	if !ok {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", field+" must be named provider/model.")
		return false
	}
	if !slices.Contains(s.models.Providers(), provider) {
		s.writeError(w, r, http.StatusBadRequest, "provider_not_configured", providerOff)
		return false
	}
	return true
}
