package store

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	snippetBefore = 30
	snippetLength = 140
)

var SearchResults = Limit{Setting: "search_results", Start: 50, Least: 10, Most: 200}

var withoutMarks = strings.NewReplacer("**", "", "`", "")

type Found struct {
	Job       Job
	MessageID int64
	Snippet   string
}

func (s *Store) Search(ctx context.Context, asked string, limit int) ([]Found, error) {
	words := strings.Fields(strings.ToLower(asked))
	results := []Found{}
	if len(words) == 0 {
		return results, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobColumnsOf("jobs")+`, messages.id, messages.role, messages.content_text
		FROM jobs JOIN messages ON messages.job_id = jobs.id
		WHERE messages.role IN (?, ?) AND messages.set_aside IS NULL ORDER BY jobs.public_id DESC, messages.id DESC`, RoleOwner, RoleAgent)
	if err != nil {
		return nil, fmt.Errorf("search jobs: %w", err)
	}
	defer rows.Close()

	var settled, titled int64
	for rows.Next() {
		var messageID int64
		var role, text string
		job, err := scanJob(func(dest ...any) error { return rows.Scan(append(dest, &messageID, &role, &text)...) })
		if err != nil {
			return nil, fmt.Errorf("search jobs: %w", err)
		}
		if job.ID == settled {
			continue
		}
		inText := holdsAll(text, words)
		inTitle := job.ID != titled && holdsAll(job.Title, words)
		if !inText && !inTitle {
			continue
		}
		if job.ID != titled {
			if len(results) == limit {
				break
			}
			results = append(results, Found{Job: job})
			titled = job.ID
		}
		if inText {
			results[len(results)-1].MessageID = messageID
			if role == RoleAgent {
				text = withoutMarks.Replace(text)
			}
			results[len(results)-1].Snippet = snippet(text, words)
			settled = job.ID
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search jobs: %w", err)
	}
	return results, nil
}

func jobColumnsOf(table string) string {
	return table + "." + strings.ReplaceAll(jobColumns, ", ", ", "+table+".")
}

func holdsAll(text string, words []string) bool {
	lowered := strings.ToLower(text)
	for _, word := range words {
		if !strings.Contains(lowered, word) {
			return false
		}
	}
	return true
}

func snippet(text string, words []string) string {
	line := strings.Join(strings.Fields(text), " ")
	lowered := strings.ToLower(line)
	first := len(lowered)
	for _, word := range words {
		if at := strings.Index(lowered, word); at >= 0 {
			first = min(first, at)
		}
	}
	if first == len(lowered) {
		first = 0
	}
	characters := []rune(line)
	from := max(0, utf8.RuneCountInString(lowered[:first])-snippetBefore)
	to := min(len(characters), from+snippetLength)
	cut := string(characters[from:to])
	if from > 0 {
		if _, rest, found := strings.Cut(cut, " "); found {
			cut = rest
		}
		cut = "…" + cut
	}
	if to < len(characters) {
		cut += "…"
	}
	return cut
}
