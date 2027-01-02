package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/aaronburt/jamjar/internal/auth"
	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/passkeys"
	"github.com/aaronburt/jamjar/internal/store"
)

type Store interface {
	Ping(ctx context.Context) error
	OwnerPasswordHash(ctx context.Context) (hash string, set bool, err error)
	CreateOwnerPassword(ctx context.Context, hash string, at time.Time) (created bool, err error)
	ReplaceOwnerPassword(ctx context.Context, hash string, at time.Time) error
	CreateSession(ctx context.Context, session store.Session) error
	FindSession(ctx context.Context, idHash string) (store.Session, bool, error)
	Sessions(ctx context.Context, now time.Time) ([]store.Session, error)
	TouchSession(ctx context.Context, idHash string, at time.Time) error
	DeleteSession(ctx context.Context, idHash string) error
	DeleteOtherSessions(ctx context.Context, keepIDHash string) error
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
	PasskeyUserID(ctx context.Context) ([]byte, error)
	Passkeys(ctx context.Context) ([]store.Passkey, error)
	AddPasskey(ctx context.Context, passkey store.Passkey) error
	UsePasskey(ctx context.Context, id string, credential []byte, at time.Time) (found bool, err error)
	DeletePasskey(ctx context.Context, id string) (found bool, err error)
	CreateJob(ctx context.Context, asked store.NewJob, at time.Time) (store.Job, store.Message, error)
	FindJobByPublicID(ctx context.Context, publicID string) (store.Job, bool, error)
	ListJobs(ctx context.Context, before *store.PageMark, limit int) ([]store.Job, error)
	ListJobsNeedingTheOwner(ctx context.Context) ([]store.Job, error)
	JobMessages(ctx context.Context, jobID int64) ([]store.Message, error)
	AddOwnerMessage(ctx context.Context, jobID int64, asked store.NewMessage, at time.Time) (store.Job, store.Message, bool, error)
	ChangeJob(ctx context.Context, jobID int64, change store.JobChange) (store.Job, bool, error)
	StopJob(ctx context.Context, jobID int64, at time.Time) (store.Job, store.EndOutcome, error)
	MarkJobDone(ctx context.Context, jobID int64, at time.Time) (store.Job, store.EndOutcome, error)
	DeleteJob(ctx context.Context, jobID int64) (waitingFiles []string, found bool, err error)
	JobChecks(ctx context.Context, jobID int64) ([]store.Check, error)
	JobReplies(ctx context.Context, jobID int64) ([]store.Reply, error)
	RegenerateReply(ctx context.Context, jobID int64, at time.Time) (store.Job, error)
	ShowReply(ctx context.Context, jobID, messageID int64, place int) (store.Job, error)
	AnswerCheck(ctx context.Context, jobID, checkID int64, answer string, at time.Time) (store.Job, store.Check, error)
	Memory(ctx context.Context) (store.Memory, error)
	AddNote(ctx context.Context, text string, at time.Time) error
	ChangeNote(ctx context.Context, id int64, text string, at time.Time) error
	DeleteNote(ctx context.Context, id int64, at time.Time) error
	AnswerNoteRequest(ctx context.Context, id int64, allowed bool, at time.Time) error
	Search(ctx context.Context, asked string, limit int) ([]store.Found, error)
	Setting(ctx context.Context, key string) (value string, set bool, err error)
	Limit(ctx context.Context, limit store.Limit) (int, error)
	SetSetting(ctx context.Context, key, value string, at time.Time) error
}

type JobRunner interface {
	Wake()
	Cancel(jobID int64)
}

type HeadingKeeper interface {
	Heading() string
	Wake()
	ChatDeleted(jobID int64)
}

type FileKeeper interface {
	Add(ctx context.Context, name string, content io.Reader) (store.File, error)
	Remove(ctx context.Context, id string) (bool, error)
	ChatDeleted(waitingFiles []string) error
}

type Config struct {
	Store     Store
	Logger    *slog.Logger
	PublicURL *url.URL
	Models    ModelLister

	Providers ProviderKeeper

	Checker SafetyChecker

	Files    FileKeeper
	Headings HeadingKeeper
	Jobs     JobRunner
	Live     *live.Hub
	Page     fs.FS
	Now      func() time.Time

	LiveCheckEvery time.Duration
}

type server struct {
	store        Store
	logger       *slog.Logger
	now          func() time.Time
	publicOrigin string
	models       ModelLister
	providers    ProviderKeeper
	files        FileKeeper
	headings     HeadingKeeper
	checker      SafetyChecker
	jobs         JobRunner
	live         *live.Hub
	liveCheck    time.Duration
	publicHost   string
	secureCookie bool
	crossOrigin  *http.CrossOriginProtection
	limiter      *auth.GuessLimiter
	passkeys     *passkeys.Keeper
	passwordMu   sync.Mutex
}

func ParsePublicURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("public address %q: %w", raw, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("public address %q must start with http:// or https://", raw)
	}
	if parsed.Hostname() == "" {
		return nil, fmt.Errorf("public address %q has no host name", raw)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || strings.Trim(parsed.Path, "/") != "" {
		return nil, fmt.Errorf("public address %q must be only a scheme, host and optional port", raw)
	}
	return parsed, nil
}

func New(config Config) (http.Handler, error) {
	s := &server{
		store:        config.Store,
		logger:       config.Logger,
		now:          config.Now,
		publicOrigin: origin(config.PublicURL),
		models:       config.Models,
		providers:    config.Providers,
		files:        config.Files,
		headings:     config.Headings,
		checker:      config.Checker,
		jobs:         config.Jobs,
		live:         config.Live,
		liveCheck:    config.LiveCheckEvery,
		publicHost:   config.PublicURL.Host,
		secureCookie: config.PublicURL.Scheme == "https",
		crossOrigin:  http.NewCrossOriginProtection(),
		limiter:      auth.NewGuessLimiter(config.Now),
	}
	if s.liveCheck == 0 {
		s.liveCheck = liveCheckEvery
	}
	if err := s.crossOrigin.AddTrustedOrigin(s.publicOrigin); err != nil {
		return nil, fmt.Errorf("trust public address: %w", err)
	}

	origin, err := url.Parse(s.publicOrigin)
	if err != nil {
		return nil, fmt.Errorf("read public address: %w", err)
	}
	if s.passkeys, err = passkeys.New(config.Store, origin, config.Now); err != nil {
		return nil, err
	}

	built, err := readPage(config.Page)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /api/session", s.getSession)
	mux.HandleFunc("POST /api/session", s.postSession)
	mux.HandleFunc("DELETE /api/session", s.deleteSession)
	mux.HandleFunc("POST /api/session/passkey/options", s.postPasskeySignInOptions)
	mux.HandleFunc("POST /api/session/passkey", s.postPasskeySession)
	mux.HandleFunc("PUT /api/password", s.putPassword)
	mux.HandleFunc("GET /api/sessions", s.withSession(s.getSessions))
	mux.HandleFunc("DELETE /api/sessions/{id}", s.requireSession(s.deleteOtherSession))
	mux.HandleFunc("GET /api/passkeys", s.requireSession(s.getPasskeys))
	mux.HandleFunc("POST /api/passkeys/options", s.withSession(s.postPasskeyOptions))
	mux.HandleFunc("POST /api/passkeys", s.withSession(s.postPasskey))
	mux.HandleFunc("DELETE /api/passkeys/{id}", s.requireSession(s.deletePasskey))
	mux.HandleFunc("POST /api/jobs", s.requireSession(s.postJob))
	mux.HandleFunc("GET /api/jobs", s.requireSession(s.getJobs))
	mux.HandleFunc("GET /api/jobs/{id}", s.requireSession(s.getJob))
	mux.HandleFunc("PUT /api/jobs/{id}", s.requireSession(s.putJob))
	mux.HandleFunc("DELETE /api/jobs/{id}", s.requireSession(s.deleteJob))
	mux.HandleFunc("POST /api/uploads", s.requireSession(s.postUpload))
	mux.HandleFunc("DELETE /api/uploads/{id}", s.requireSession(s.deleteUpload))
	mux.HandleFunc("POST /api/jobs/{id}/messages", s.requireSession(s.postJobMessage))
	mux.HandleFunc("POST /api/jobs/{id}/regenerate", s.requireSession(s.postRegenerate))
	mux.HandleFunc("PUT /api/jobs/{id}/replies/{message}", s.requireSession(s.putShownReply))
	mux.HandleFunc("POST /api/jobs/{id}/stop", s.requireSession(s.endJob(s.store.StopJob)))
	mux.HandleFunc("POST /api/jobs/{id}/done", s.requireSession(s.endJob(s.store.MarkJobDone)))
	mux.HandleFunc("POST /api/jobs/{id}/checks/{check}", s.requireSession(s.postCheckAnswer))
	mux.HandleFunc("GET /api/live", s.getLive)
	mux.HandleFunc("GET /api/providers", s.requireSession(s.getProviders))
	mux.HandleFunc("PUT /api/providers/{provider}", s.requireSession(s.putProvider))
	mux.HandleFunc("DELETE /api/providers/{provider}", s.requireSession(s.deleteProvider))
	mux.HandleFunc("GET /api/providers/{provider}/models", s.requireSession(s.getProviderModels))
	mux.HandleFunc("GET /api/thinking", s.requireSession(s.getThinking))
	mux.HandleFunc("GET /api/settings", s.requireSession(s.getSettings))
	mux.HandleFunc("PUT /api/settings", s.requireSession(s.putSettings))
	mux.HandleFunc("GET "+logoAddress, s.requireSession(s.getLogo))
	mux.HandleFunc("PUT "+logoAddress, s.requireSession(s.putLogo))
	mux.HandleFunc("DELETE "+logoAddress, s.requireSession(s.deleteLogo))
	mux.HandleFunc("GET /api/safety-check/instructions", s.requireSession(s.getSafetyCheckInstructions))
	mux.HandleFunc("GET /api/notes", s.requireSession(s.getNotes))
	mux.HandleFunc("POST /api/notes", s.requireSession(s.postNote))
	mux.HandleFunc("PUT /api/notes/{id}", s.requireSession(s.putNote))
	mux.HandleFunc("DELETE /api/notes/{id}", s.requireSession(s.deleteNote))
	mux.HandleFunc("POST /api/note-requests/{id}", s.requireSession(s.postNoteAnswer))
	mux.HandleFunc("GET /api/search", s.requireSession(s.getSearch))
	mux.HandleFunc("/api/", s.requireSession(s.notFound))
	mux.Handle("/", built)
	return withSecurityHeaders(s.refuseOtherWebsites(mux)), nil
}

func origin(publicURL *url.URL) string {
	host := publicURL.Host
	defaultPort := map[string]string{"http": "80", "https": "443"}[publicURL.Scheme]
	if publicURL.Port() == defaultPort {
		host = publicURL.Hostname()
	}
	return publicURL.Scheme + "://" + host
}

func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		s.logger.ErrorContext(r.Context(), "health check failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		s.writeLine(r.Context(), w, "database unavailable")
		return
	}
	s.writeLine(r.Context(), w, "ok")
}

func (s *server) writeLine(ctx context.Context, w io.Writer, line string) {
	if _, err := io.WriteString(w, line+"\n"); err != nil {
		s.logger.ErrorContext(ctx, "write response failed", "error", err)
	}
}

func (s *server) refuseOtherWebsites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.checkSameWebsite(r); err != nil {
			s.refuseOtherWebsite(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) refuseOtherWebsite(w http.ResponseWriter, r *http.Request, err error) {
	s.logger.WarnContext(r.Context(), "request from another website refused", "error", err, "path", r.URL.Path)
	s.writeError(w, r, http.StatusForbidden, "cross_site_request", "Requests from other websites are refused.")
}

func (s *server) checkSameWebsite(r *http.Request) error {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return nil
	}
	if err := s.checkBrowserOrigin(r); err != nil {
		return err
	}
	return s.crossOrigin.Check(r)
}

func (s *server) checkBrowserOrigin(r *http.Request) error {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return errors.New("browser marked the request as coming from another site")
	}
	if sent := r.Header.Get("Origin"); sent != "" && sent != s.publicOrigin {
		return errors.New("origin is not the public address")
	}
	return nil
}
