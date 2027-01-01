package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxSearchResults    = 10
	searchTimeout       = 20 * time.Second
	maxSearchAnswerSize = 5 << 20
)

type Found struct {
	Title   string `json:"title"`
	Address string `json:"url"`
	Extract string `json:"content"`
}

type Searcher struct {
	address string
	http    *http.Client
}

func NewSearcher(address string) *Searcher {
	return &Searcher{address: address, http: &http.Client{Timeout: searchTimeout}}
}

func (s *Searcher) Search(ctx context.Context, words string) ([]Found, error) {
	query := url.Values{"q": {words}, "format": {"json"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.address+"/search?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("make the search request: %w", err)
	}
	response, err := s.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("reach the search program: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the search program answered %s", response.Status)
	}
	var answer struct {
		Results      []Found    `json:"results"`
		Unresponsive [][]string `json:"unresponsive_engines"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxSearchAnswerSize)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("read the search program's answer: %w", err)
	}
	if len(answer.Results) == 0 && len(answer.Unresponsive) > 0 {
		silent := make([]string, len(answer.Unresponsive))
		for i, engine := range answer.Unresponsive {
			silent[i] = strings.Join(engine, ": ")
		}
		return nil, fmt.Errorf("no search engine answered (%s)", strings.Join(silent, ", "))
	}
	return answer.Results[:min(len(answer.Results), maxSearchResults)], nil
}
