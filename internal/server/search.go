package server

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/aaronburt/jamjar/internal/store"
)

const maxSearchLength = 200

type foundJSON struct {
	Job       jobJSON `json:"job"`
	MessageID int64   `json:"message_id,omitempty"`
	Snippet   string  `json:"snippet"`
}

func (s *server) getSearch(w http.ResponseWriter, r *http.Request) {
	asked := strings.TrimSpace(r.URL.Query().Get("q"))
	if asked == "" || utf8.RuneCountInString(asked) > maxSearchLength {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "q must have 1 to 200 characters.")
		return
	}
	most, err := s.store.Limit(r.Context(), store.SearchResults)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	results, err := s.store.Search(r.Context(), asked, most)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	answer := struct {
		Results []foundJSON `json:"results"`
	}{make([]foundJSON, 0, len(results))}
	for _, result := range results {
		answer.Results = append(answer.Results, foundJSON{Job: toJobJSON(result.Job), MessageID: result.MessageID, Snippet: result.Snippet})
	}
	s.writeJSON(w, r, http.StatusOK, answer)
}
