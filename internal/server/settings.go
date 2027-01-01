package server

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/headings"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
	"github.com/aaronburt/jamjar/internal/titles"
)

const (
	defaultModelSetting = "default_model"
	foldStepsSetting    = "fold_steps"
	maxOwnerName        = 50
	maxServiceName      = 30
)

type settingsJSON struct {
	DefaultModel         string `json:"default_model"`
	ClassifierModel      string `json:"classifier_model"`
	ClassifierStrictness string `json:"classifier_strictness"`
	WebAccess            bool   `json:"web_access"`
	JobsAtOnce           int    `json:"jobs_at_once"`
	PauseAfter           int    `json:"pause_after"`
	FoldSteps            bool   `json:"fold_steps"`
	RelaxedAbout         string `json:"classifier_relaxed_about"`
	StrictAbout          string `json:"classifier_strict_about"`
	CheckCommands        bool   `json:"check_commands"`
	TitleModel           string `json:"title_model"`
	AutomaticSummaries   bool   `json:"automatic_summaries"`
	OwnerName            string `json:"owner_name"`
	Instructions         string `json:"instructions"`
	DefaultInstructions  string `json:"default_instructions"`
	NoteLength           int    `json:"note_length"`
	MemorySize           int    `json:"memory_size"`
	SearchResults        int    `json:"search_results"`
	ServiceName          string `json:"service_name"`
	HeadingModel         string `json:"heading_model"`
	SuggestedHeading     bool   `json:"suggested_heading"`
	HeadingMorning       string `json:"heading_morning"`
	HeadingAfternoon     string `json:"heading_afternoon"`
	HeadingEvening       string `json:"heading_evening"`
	HeadingNight         string `json:"heading_night"`
	HeadingChats         int    `json:"heading_chats"`
	TimeZone             string `json:"time_zone"`
}

type settingsEnvelope struct {
	Settings settingsJSON `json:"settings"`
	Heading  string       `json:"heading,omitempty"`
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	s.writeSettings(w, r)
}

func (s *server) writeSettings(w http.ResponseWriter, r *http.Request) {
	stored := map[string]string{outside.StrictnessSetting: outside.Balanced}
	for _, part := range headings.Parts {
		stored[part.Setting] = part.Start
	}
	for _, key := range []string{defaultModelSetting, outside.ModelSetting, outside.StrictnessSetting, outside.SwitchSetting, foldStepsSetting, outside.RelaxedSetting, outside.StrictSetting, outside.CommandsSetting, titles.ModelSetting, titles.SwitchSetting, agent.OwnerNameSetting, agent.ServiceNameSetting, headings.ModelSetting, headings.SwitchSetting, headings.TimeZoneSetting, headings.Morning, headings.Afternoon, headings.Evening, headings.Night} {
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
	for _, limit := range []agent.Limit{agent.JobsAtOnce, agent.PauseAfter, store.NoteLength, store.MemorySize, store.SearchResults, headings.Chats} {
		number, err := s.store.Limit(r.Context(), limit)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		numbers[limit.Setting] = number
	}
	instructions, starting, err := agent.Instructions(r.Context(), s.store)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, settingsEnvelope{Heading: s.headings.Heading(), Settings: settingsJSON{
		DefaultModel:         stored[defaultModelSetting],
		ClassifierModel:      stored[outside.ModelSetting],
		ClassifierStrictness: stored[outside.StrictnessSetting],
		WebAccess:            stored[outside.SwitchSetting] != outside.SwitchOff,
		JobsAtOnce:           numbers[agent.JobsAtOnce.Setting],
		PauseAfter:           numbers[agent.PauseAfter.Setting],
		FoldSteps:            stored[foldStepsSetting] != outside.SwitchOff,
		RelaxedAbout:         stored[outside.RelaxedSetting],
		StrictAbout:          stored[outside.StrictSetting],
		CheckCommands:        stored[outside.CommandsSetting] == outside.SwitchOn,
		TitleModel:           stored[titles.ModelSetting],
		AutomaticSummaries:   stored[titles.SwitchSetting] != outside.SwitchOff,
		OwnerName:            stored[agent.OwnerNameSetting],
		Instructions:         instructions,
		DefaultInstructions:  starting,
		NoteLength:           numbers[store.NoteLength.Setting],
		MemorySize:           numbers[store.MemorySize.Setting],
		SearchResults:        numbers[store.SearchResults.Setting],
		ServiceName:          stored[agent.ServiceNameSetting],
		HeadingModel:         stored[headings.ModelSetting],
		SuggestedHeading:     stored[headings.SwitchSetting] != outside.SwitchOff,
		HeadingMorning:       stored[headings.Morning],
		HeadingAfternoon:     stored[headings.Afternoon],
		HeadingEvening:       stored[headings.Evening],
		HeadingNight:         stored[headings.Night],
		HeadingChats:         numbers[headings.Chats.Setting],
		TimeZone:             stored[headings.TimeZoneSetting],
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
		RelaxedAbout         *string `json:"classifier_relaxed_about"`
		StrictAbout          *string `json:"classifier_strict_about"`
		CheckCommands        *bool   `json:"check_commands"`
		TitleModel           *string `json:"title_model"`
		AutomaticSummaries   *bool   `json:"automatic_summaries"`
		OwnerName            *string `json:"owner_name"`
		Instructions         *string `json:"instructions"`
		NoteLength           *int    `json:"note_length"`
		MemorySize           *int    `json:"memory_size"`
		SearchResults        *int    `json:"search_results"`
		ServiceName          *string `json:"service_name"`
		HeadingModel         *string `json:"heading_model"`
		SuggestedHeading     *bool   `json:"suggested_heading"`
		HeadingMorning       *string `json:"heading_morning"`
		HeadingAfternoon     *string `json:"heading_afternoon"`
		HeadingEvening       *string `json:"heading_evening"`
		HeadingNight         *string `json:"heading_night"`
		HeadingChats         *int    `json:"heading_chats"`
		TimeZone             *string `json:"time_zone"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	changes := map[string]string{}
	for _, chosen := range []struct {
		setting string
		model   *string
	}{{defaultModelSetting, request.DefaultModel}, {outside.ModelSetting, request.ClassifierModel}, {titles.ModelSetting, request.TitleModel}, {headings.ModelSetting, request.HeadingModel}} {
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
	}{{outside.SwitchSetting, request.WebAccess}, {foldStepsSetting, request.FoldSteps}, {outside.CommandsSetting, request.CheckCommands}, {titles.SwitchSetting, request.AutomaticSummaries}, {headings.SwitchSetting, request.SuggestedHeading}} {
		if asked.on == nil {
			continue
		}
		changes[asked.setting] = outside.SwitchOff
		if *asked.on {
			changes[asked.setting] = outside.SwitchOn
		}
	}
	for _, asked := range []struct {
		setting string
		field   string
		rules   *string
	}{{outside.RelaxedSetting, "classifier_relaxed_about", request.RelaxedAbout}, {outside.StrictSetting, "classifier_strict_about", request.StrictAbout}} {
		if asked.rules == nil {
			continue
		}
		if !s.ownRulesFit(w, r, asked.field, *asked.rules) {
			return
		}
		changes[asked.setting] = strings.TrimSpace(*asked.rules)
	}
	for _, asked := range []struct {
		setting     string
		name        *string
		least, most int
	}{{agent.OwnerNameSetting, request.OwnerName, 1, maxOwnerName}, {agent.ServiceNameSetting, request.ServiceName, 0, maxServiceName}} {
		if asked.name == nil {
			continue
		}
		name := strings.Join(strings.Fields(*asked.name), " ")
		if length := utf8.RuneCountInString(name); length < asked.least || length > asked.most {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("%s must have %d to %d characters.", asked.setting, asked.least, asked.most))
			return
		}
		changes[asked.setting] = name
	}
	for _, asked := range []struct {
		limit  agent.Limit
		number *int
	}{{agent.JobsAtOnce, request.JobsAtOnce}, {agent.PauseAfter, request.PauseAfter}, {store.NoteLength, request.NoteLength}, {store.MemorySize, request.MemorySize}, {store.SearchResults, request.SearchResults}, {headings.Chats, request.HeadingChats}} {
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
	if request.Instructions != nil {
		own := strings.TrimSpace(*request.Instructions)
		if own == "" || utf8.RuneCountInString(own) > agent.MaxInstructions {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("instructions must have 1 to %d characters.", agent.MaxInstructions))
			return
		}
		_, starting, err := agent.Instructions(r.Context(), s.store)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		if own == starting {
			own = ""
		}
		changes[agent.InstructionsSetting] = own
	}
	for _, asked := range []struct {
		setting string
		start   *string
	}{{headings.Morning, request.HeadingMorning}, {headings.Afternoon, request.HeadingAfternoon}, {headings.Evening, request.HeadingEvening}, {headings.Night, request.HeadingNight}} {
		if asked.start == nil {
			continue
		}
		if _, ok := headings.ReadTime(*asked.start); !ok {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", asked.setting+" must be a time such as 05:00.")
			return
		}
		changes[asked.setting] = *asked.start
	}
	if request.TimeZone != nil {
		if !headings.IsTimeZone(*request.TimeZone) {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", "time_zone must be a name such as Europe/London.")
			return
		}
		changes[headings.TimeZoneSetting] = *request.TimeZone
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
	s.headings.Wake()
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
