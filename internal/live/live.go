package live

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/aaronburt/jamjar/internal/store"
)

const (
	SourceThinking = "thinking"
	SourceReply    = "reply"
	SourceCommand  = "command"

	backlog = 256
)

type Event struct {
	Job     *store.Job
	Message *store.Message
	Check   *store.Check
	Text    *Text
	Notes   bool
	Heading *string
	Deleted string
	Replies string
}

type Text struct {
	JobPublicID string
	Source      string
	Text        string
	Start       bool
}

type JobFinder interface {
	FindJob(ctx context.Context, id int64) (store.Job, bool, error)
}

type Hub struct {
	jobs      JobFinder
	logger    *slog.Logger
	announces sync.Mutex

	mu     sync.Mutex
	pages  map[*Page]struct{}
	runs   map[int64]*Run
	closed bool
}

type Page struct {
	Events <-chan Event
	events chan Event
	cut    func()
}

type Run struct {
	hub         *Hub
	jobID       int64
	jobPublicID string
	source      string
	text        strings.Builder
}

func NewHub(jobs JobFinder, logger *slog.Logger) *Hub {
	return &Hub{jobs: jobs, logger: logger, pages: map[*Page]struct{}{}, runs: map[int64]*Run{}}
}

func (h *Hub) Join(cut func()) *Page {
	h.mu.Lock()
	defer h.mu.Unlock()
	events := make(chan Event, backlog)
	page := &Page{Events: events, events: events, cut: cut}
	if h.closed {
		cut()
		return page
	}
	h.pages[page] = struct{}{}
	for _, jobID := range slices.Sorted(maps.Keys(h.runs)) {
		if run := h.runs[jobID]; run.text.Len() > 0 {
			h.send(page, Event{Text: &Text{JobPublicID: run.jobPublicID, Source: run.source, Text: run.text.String(), Start: true}})
		}
	}
	return page
}

func (h *Hub) Leave(page *Page) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.pages, page)
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	h.cutEveryPage()
}

func (h *Hub) JobChanged(ctx context.Context, jobID int64) {
	h.announces.Lock()
	defer h.announces.Unlock()
	job, found, err := h.jobs.FindJob(context.WithoutCancel(ctx), jobID)
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		h.logger.ErrorContext(ctx, "changed job could not be read for the live channel", "job", jobID, "error", err)
		h.cutEveryPage()
		return
	}
	if found {
		h.sendAll(Event{Job: &job})
	}
}

func (h *Hub) JobDeleted(job store.Job) {
	h.announces.Lock()
	defer h.announces.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.runs, job.ID)
	h.sendAll(Event{Deleted: job.PublicID})
}

func (h *Hub) MessageSaved(message store.Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if run := h.runs[message.JobID]; run != nil && message.Role != store.RoleOwner {
		run.text.Reset()
	}
	h.sendAll(Event{Message: &message})
}

func (h *Hub) RepliesChanged(job store.Job) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendAll(Event{Replies: job.PublicID})
}

func (h *Hub) CheckSaved(check store.Check) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendAll(Event{Check: &check})
}

func (h *Hub) NotesChanged() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendAll(Event{Notes: true})
}

func (h *Hub) HeadingChanged(heading string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sendAll(Event{Heading: &heading})
}

func (h *Hub) Follow(job store.Job) *Run {
	h.mu.Lock()
	defer h.mu.Unlock()
	run := &Run{hub: h, jobID: job.ID, jobPublicID: job.PublicID}
	h.runs[job.ID] = run
	return run
}

func (r *Run) Begin(source string) {
	r.hub.mu.Lock()
	defer r.hub.mu.Unlock()
	r.source = source
	r.text.Reset()
}

func (r *Run) Write(text string) {
	r.hub.mu.Lock()
	defer r.hub.mu.Unlock()
	if text == "" || r.hub.runs[r.jobID] != r {
		return
	}
	start := r.text.Len() == 0
	r.text.WriteString(text)
	r.hub.sendAll(Event{Text: &Text{JobPublicID: r.jobPublicID, Source: r.source, Text: text, Start: start}})
}

func (r *Run) End() {
	r.hub.mu.Lock()
	defer r.hub.mu.Unlock()
	if r.hub.runs[r.jobID] == r {
		delete(r.hub.runs, r.jobID)
	}
}

func (h *Hub) sendAll(event Event) {
	for page := range h.pages {
		h.send(page, event)
	}
}

func (h *Hub) send(page *Page, event Event) {
	select {
	case page.events <- event:
	default:
		delete(h.pages, page)
		page.cut()
	}
}

func (h *Hub) cutEveryPage() {
	for page := range h.pages {
		delete(h.pages, page)
		page.cut()
	}
}
