package server

import (
	"context"
	"fmt"
	"net/http"
	"unicode/utf8"

	"github.com/aaronburt/jamjar/internal/outside"
)

type SafetyChecker interface {
	Rules(ctx context.Context) (outside.Rules, error)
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
