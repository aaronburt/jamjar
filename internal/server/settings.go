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
	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
	"github.com/aaronburt/jamjar/internal/titles"
	"github.com/aaronburt/jamjar/internal/uploads"
)

const (
	defaultModelSetting = "default_model"
	foldStepsSetting    = "fold_steps"
	homeQuestionSetting = "home_question"
	maxOwnerName        = 50
	maxHomeQuestion     = 80

	newChatWebSetting         = "new_chat_web"
	newChatSafetyCheckSetting = "new_chat_safety_check"
	newChatCommandsSetting    = "new_chat_commands"
	newChatMemorySetting      = "new_chat_memory"
	newChatInternetSetting    = "new_chat_internet"
	maxCalledName             = 30
)

var limits = []store.Limit{
	agent.JobsAtOnce, agent.PauseAfter, agent.ReplyLength, agent.Retries, agent.StepOutput, agent.CommandSeconds, agent.AskAfter,
	store.ReplyWait, store.NoteLength, store.MemorySize, store.SearchResults,
	titles.CheckEvery,
	uploads.LargestFile, uploads.FilesPerMessage, uploads.KeepUnsent,
	outside.WebResults, outside.PageWait, outside.PageText,
	sessionHours, wrongPasswords, passwordWait, shortestPassword,
	headings.Chats,
}

type numberJSON struct {
	Value int `json:"value"`
	Start int `json:"start"`
	Least int `json:"least"`
	Most  int `json:"most"`
}

type settingsJSON struct {
	DefaultModel             string                `json:"default_model"`
	ClassifierModel          string                `json:"classifier_model"`
	ClassifierStrictness     string                `json:"classifier_strictness"`
	WebAccess                bool                  `json:"web_access"`
	FoldSteps                bool                  `json:"fold_steps"`
	RelaxedAbout             string                `json:"classifier_relaxed_about"`
	StrictAbout              string                `json:"classifier_strict_about"`
	CheckCommands            bool                  `json:"check_commands"`
	TitleModel               string                `json:"title_model"`
	AutomaticSummaries       bool                  `json:"automatic_summaries"`
	OwnerName                string                `json:"owner_name"`
	Instructions             string                `json:"instructions"`
	DefaultInstructions      string                `json:"default_instructions"`
	TitleInstructions        string                `json:"title_instructions"`
	DefaultTitleInstructions string                `json:"default_title_instructions"`
	HomeQuestion             string                `json:"home_question"`
	NewChatWeb               bool                  `json:"new_chat_web"`
	NewChatSafetyCheck       bool                  `json:"new_chat_safety_check"`
	NewChatCommands          bool                  `json:"new_chat_commands"`
	NewChatMemory            bool                  `json:"new_chat_memory"`
	NewChatInternet          string                `json:"new_chat_internet"`
	Numbers                  map[string]numberJSON `json:"numbers"`
	ServiceName              string                `json:"service_name"`
	AgentName                string                `json:"agent_name"`
	ReplyStyle               string                `json:"reply_style"`
	Logo                     string                `json:"logo"`
	HeadingModel             string                `json:"heading_model"`
	SuggestedHeading         bool                  `json:"suggested_heading"`
	HeadingMorning           string                `json:"heading_morning"`
	HeadingAfternoon         string                `json:"heading_afternoon"`
	HeadingEvening           string                `json:"heading_evening"`
	HeadingNight             string                `json:"heading_night"`
	StartingTimes            map[string]string     `json:"starting_times"`
	TimeZone                 string                `json:"time_zone"`
	DefaultThinking          string                `json:"default_model_thinking"`
	ClassifierThinking       string                `json:"classifier_model_thinking"`
	TitleThinking            string                `json:"title_model_thinking"`
	HeadingThinking          string                `json:"heading_model_thinking"`
}

type settingsEnvelope struct {
	Settings settingsJSON `json:"settings"`
	Heading  string       `json:"heading,omitempty"`
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	s.writeSettings(w, r)
}

func (s *server) writeSettings(w http.ResponseWriter, r *http.Request) {
	stored := map[string]string{outside.StrictnessSetting: outside.Balanced, newChatInternetSetting: internet.Limited, agent.ReplyStyleSetting: agent.RepliesVisual}
	startingTimes := map[string]string{}
	for _, part := range headings.Parts {
		stored[part.Setting] = part.Start
		startingTimes[part.Setting] = part.Start
	}
	for _, key := range []string{defaultModelSetting, llm.ThinkingSetting(defaultModelSetting), llm.ThinkingSetting(outside.ModelSetting), llm.ThinkingSetting(titles.ModelSetting), llm.ThinkingSetting(headings.ModelSetting), outside.ModelSetting, outside.StrictnessSetting, outside.SwitchSetting, foldStepsSetting, outside.RelaxedSetting, outside.StrictSetting, outside.CommandsSetting, titles.ModelSetting, titles.SwitchSetting, homeQuestionSetting, newChatWebSetting, newChatSafetyCheckSetting, newChatCommandsSetting, newChatMemorySetting, newChatInternetSetting, agent.OwnerNameSetting, agent.ServiceNameSetting, agent.AgentNameSetting, agent.ReplyStyleSetting, logoSetting, headings.ModelSetting, headings.SwitchSetting, headings.TimeZoneSetting, headings.Morning, headings.Afternoon, headings.Evening, headings.Night} {
		value, set, err := s.store.Setting(r.Context(), key)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		if set {
			stored[key] = value
		}
	}
	numbers := map[string]numberJSON{}
	for _, limit := range limits {
		number, err := s.store.Limit(r.Context(), limit)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		numbers[limit.Setting] = numberJSON{Value: number, Start: limit.Start, Least: limit.Least, Most: limit.Most}
	}
	instructions, starting, err := agent.Instructions(r.Context(), s.store)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	titleInstructions, err := titles.CurrentInstructions(r.Context(), s.store)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, settingsEnvelope{Heading: s.headings.Heading(), Settings: settingsJSON{
		DefaultModel:             stored[defaultModelSetting],
		DefaultThinking:          stored[llm.ThinkingSetting(defaultModelSetting)],
		ClassifierModel:          stored[outside.ModelSetting],
		ClassifierThinking:       stored[llm.ThinkingSetting(outside.ModelSetting)],
		ClassifierStrictness:     stored[outside.StrictnessSetting],
		WebAccess:                stored[outside.SwitchSetting] != outside.SwitchOff,
		FoldSteps:                stored[foldStepsSetting] != outside.SwitchOff,
		RelaxedAbout:             stored[outside.RelaxedSetting],
		StrictAbout:              stored[outside.StrictSetting],
		CheckCommands:            stored[outside.CommandsSetting] == outside.SwitchOn,
		TitleModel:               stored[titles.ModelSetting],
		TitleThinking:            stored[llm.ThinkingSetting(titles.ModelSetting)],
		AutomaticSummaries:       stored[titles.SwitchSetting] != outside.SwitchOff,
		OwnerName:                stored[agent.OwnerNameSetting],
		Instructions:             instructions,
		DefaultInstructions:      starting,
		TitleInstructions:        titleInstructions,
		DefaultTitleInstructions: titles.StartingInstructions,
		HomeQuestion:             stored[homeQuestionSetting],
		NewChatWeb:               stored[newChatWebSetting] != outside.SwitchOff,
		NewChatSafetyCheck:       stored[newChatSafetyCheckSetting] != outside.SwitchOff,
		NewChatCommands:          stored[newChatCommandsSetting] != outside.SwitchOff,
		NewChatMemory:            stored[newChatMemorySetting] != outside.SwitchOff,
		NewChatInternet:          stored[newChatInternetSetting],
		Numbers:                  numbers,
		ServiceName:              stored[agent.ServiceNameSetting],
		AgentName:                stored[agent.AgentNameSetting],
		ReplyStyle:               stored[agent.ReplyStyleSetting],
		Logo:                     addressOfLogo(stored[logoSetting]),
		HeadingModel:             stored[headings.ModelSetting],
		HeadingThinking:          stored[llm.ThinkingSetting(headings.ModelSetting)],
		SuggestedHeading:         stored[headings.SwitchSetting] != outside.SwitchOff,
		HeadingMorning:           stored[headings.Morning],
		HeadingAfternoon:         stored[headings.Afternoon],
		HeadingEvening:           stored[headings.Evening],
		HeadingNight:             stored[headings.Night],
		StartingTimes:            startingTimes,
		TimeZone:                 stored[headings.TimeZoneSetting],
	}})
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	var request struct {
		DefaultModel         *string        `json:"default_model"`
		DefaultThinking      *string        `json:"default_model_thinking"`
		ClassifierModel      *string        `json:"classifier_model"`
		ClassifierThinking   *string        `json:"classifier_model_thinking"`
		ClassifierStrictness *string        `json:"classifier_strictness"`
		WebAccess            *bool          `json:"web_access"`
		FoldSteps            *bool          `json:"fold_steps"`
		RelaxedAbout         *string        `json:"classifier_relaxed_about"`
		StrictAbout          *string        `json:"classifier_strict_about"`
		CheckCommands        *bool          `json:"check_commands"`
		TitleModel           *string        `json:"title_model"`
		TitleThinking        *string        `json:"title_model_thinking"`
		AutomaticSummaries   *bool          `json:"automatic_summaries"`
		OwnerName            *string        `json:"owner_name"`
		Instructions         *string        `json:"instructions"`
		TitleInstructions    *string        `json:"title_instructions"`
		HomeQuestion         *string        `json:"home_question"`
		NewChatWeb           *bool          `json:"new_chat_web"`
		NewChatSafetyCheck   *bool          `json:"new_chat_safety_check"`
		NewChatCommands      *bool          `json:"new_chat_commands"`
		NewChatMemory        *bool          `json:"new_chat_memory"`
		NewChatInternet      *string        `json:"new_chat_internet"`
		Numbers              map[string]int `json:"numbers"`
		ServiceName          *string        `json:"service_name"`
		AgentName            *string        `json:"agent_name"`
		ReplyStyle           *string        `json:"reply_style"`
		HeadingModel         *string        `json:"heading_model"`
		HeadingThinking      *string        `json:"heading_model_thinking"`
		SuggestedHeading     *bool          `json:"suggested_heading"`
		HeadingMorning       *string        `json:"heading_morning"`
		HeadingAfternoon     *string        `json:"heading_afternoon"`
		HeadingEvening       *string        `json:"heading_evening"`
		HeadingNight         *string        `json:"heading_night"`
		TimeZone             *string        `json:"time_zone"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	changes := map[string]string{}
	for _, chosen := range []struct {
		setting  string
		model    *string
		thinking *string
	}{
		{defaultModelSetting, request.DefaultModel, request.DefaultThinking},
		{outside.ModelSetting, request.ClassifierModel, request.ClassifierThinking},
		{titles.ModelSetting, request.TitleModel, request.TitleThinking},
		{headings.ModelSetting, request.HeadingModel, request.HeadingThinking},
	} {
		if chosen.model == nil && chosen.thinking == nil {
			continue
		}
		model, _, err := s.store.Setting(r.Context(), chosen.setting)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		if chosen.model != nil {
			model = *chosen.model
			changes[chosen.setting] = model
		}
		if !s.modelIsUsable(w, r, chosen.setting, model) {
			return
		}
		thinkingSetting := llm.ThinkingSetting(chosen.setting)
		before, _, err := s.store.Setting(r.Context(), thinkingSetting)
		if err != nil {
			s.writeInternalError(w, r, err)
			return
		}
		level, ok := s.thinkingFor(w, r, model, chosen.thinking, before)
		if !ok {
			return
		}
		changes[thinkingSetting] = level
	}
	if request.ClassifierStrictness != nil {
		if !outside.IsStrictness(*request.ClassifierStrictness) {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", "classifier_strictness must be lenient, balanced or strict.")
			return
		}
		changes[outside.StrictnessSetting] = *request.ClassifierStrictness
	}
	if request.ReplyStyle != nil {
		if *request.ReplyStyle != agent.RepliesVisual && *request.ReplyStyle != agent.RepliesText {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", "reply_style must be visual or text.")
			return
		}
		changes[agent.ReplyStyleSetting] = *request.ReplyStyle
	}
	if request.NewChatInternet != nil {
		if !s.levelIsKnown(w, r, newChatInternetSetting, *request.NewChatInternet) {
			return
		}
		changes[newChatInternetSetting] = *request.NewChatInternet
	}
	for _, asked := range []struct {
		setting string
		on      *bool
	}{{outside.SwitchSetting, request.WebAccess}, {foldStepsSetting, request.FoldSteps}, {outside.CommandsSetting, request.CheckCommands}, {titles.SwitchSetting, request.AutomaticSummaries}, {newChatWebSetting, request.NewChatWeb}, {newChatSafetyCheckSetting, request.NewChatSafetyCheck}, {newChatCommandsSetting, request.NewChatCommands}, {newChatMemorySetting, request.NewChatMemory}, {headings.SwitchSetting, request.SuggestedHeading}} {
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
	}{{agent.OwnerNameSetting, request.OwnerName, 1, maxOwnerName}, {agent.ServiceNameSetting, request.ServiceName, 0, maxCalledName}, {agent.AgentNameSetting, request.AgentName, 0, maxCalledName}} {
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
	for name, number := range request.Numbers {
		index := slices.IndexFunc(limits, func(limit store.Limit) bool { return limit.Setting == name })
		if index < 0 {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("There is no number named %q.", name))
			return
		}
		if limit := limits[index]; number < limit.Least || number > limit.Most {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("%s must be from %d to %d.", name, limit.Least, limit.Most))
			return
		}
		changes[name] = strconv.Itoa(number)
	}
	if request.HomeQuestion != nil {
		question := strings.Join(strings.Fields(*request.HomeQuestion), " ")
		if utf8.RuneCountInString(question) > maxHomeQuestion {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("home_question must have at most %d characters.", maxHomeQuestion))
			return
		}
		changes[homeQuestionSetting] = question
	}
	if request.TitleInstructions != nil {
		own := strings.TrimSpace(*request.TitleInstructions)
		if own == "" || utf8.RuneCountInString(own) > titles.MaxInstructions {
			s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("title_instructions must have 1 to %d characters.", titles.MaxInstructions))
			return
		}
		if own == titles.StartingInstructions {
			own = ""
		}
		changes[titles.InstructionsSetting] = own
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
	if _, changed := request.Numbers[agent.JobsAtOnce.Setting]; changed {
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
