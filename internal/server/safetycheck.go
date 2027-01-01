package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/aaronburt/jamjar/internal/outside"
)

type SafetyChecker interface {
	Rules(ctx context.Context) (outside.Rules, error)
	Judge(ctx context.Context, question outside.Question, rules outside.Rules) outside.Verdict
}

type triedCall struct {
	tool     string
	argument string
}

const tryCommand = "command"

var triedCalls = map[string]triedCall{
	tryCommand: {outside.CommandTool, "command"},
	"page":     {outside.ReadTool, "address"},
	"search":   {outside.SearchTool, "words"},
}

func (s *server) ownRulesFit(w http.ResponseWriter, r *http.Request, field, rules string) bool {
	if utf8.RuneCountInString(rules) <= outside.MaxOwnRules {
		return true
	}
	s.writeError(w, r, http.StatusBadRequest, "invalid_request", fmt.Sprintf("%s can be up to 1,000 characters.", field))
	return false
}

func (s *server) getSafetyCheckInstructions(w http.ResponseWriter, r *http.Request) {
	rules, err := s.checker.Rules(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	paragraphs, err := rules.Instructions(false)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, struct {
		Instructions []outside.Paragraph `json:"instructions"`
	}{paragraphs})
}

func (s *server) postSafetyCheckTry(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Message string `json:"message"`
		Kind    string `json:"kind"`
		Call    string `json:"call"`
		Relaxed string `json:"classifier_relaxed_about"`
		Strict  string `json:"classifier_strict_about"`
	}
	if !s.readJSON(w, r, &request) {
		return
	}
	call, known := triedCalls[request.Kind]
	if !known || strings.TrimSpace(request.Message) == "" || strings.TrimSpace(request.Call) == "" {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "A try needs a message, a kind of call and the call.")
		return
	}
	if !s.ownRulesFit(w, r, "classifier_relaxed_about", request.Relaxed) || !s.ownRulesFit(w, r, "classifier_strict_about", request.Strict) {
		return
	}
	model, _, err := s.store.Setting(r.Context(), outside.ModelSetting)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if model == "" {
		s.writeError(w, r, http.StatusConflict, "no_classifier_model", "Choose a model for the safety check in Models first.")
		return
	}
	rules, err := s.checker.Rules(r.Context())
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if request.Kind == tryCommand && !rules.Commands {
		s.writeError(w, r, http.StatusConflict, "commands_not_checked", "Commands are not checked. Switch on Check commands too first.")
		return
	}
	rules.Relaxed, rules.Strict = strings.TrimSpace(request.Relaxed), strings.TrimSpace(request.Strict)
	arguments, err := json.Marshal(map[string]string{call.argument: request.Call})
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	verdict := s.checker.Judge(r.Context(), outside.Question{OwnerMessages: []string{request.Message}, Tool: call.tool, Arguments: arguments}, rules)
	s.writeJSON(w, r, http.StatusOK, struct {
		Verdict string `json:"verdict"`
		Note    string `json:"note"`
	}{verdict.Verdict, verdict.Note})
}
