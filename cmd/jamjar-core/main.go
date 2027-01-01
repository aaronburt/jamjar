package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/guard"
	"github.com/aaronburt/jamjar/internal/headings"
	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/live"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/page"
	"github.com/aaronburt/jamjar/internal/providers"
	"github.com/aaronburt/jamjar/internal/sandbox"
	"github.com/aaronburt/jamjar/internal/secrets"
	"github.com/aaronburt/jamjar/internal/server"
	"github.com/aaronburt/jamjar/internal/store"
	"github.com/aaronburt/jamjar/internal/titles"
	"github.com/aaronburt/jamjar/internal/uploads"
)

const (
	databasePath          = "/data/jamjar.db"
	sandboxAddress        = "http://jamjar-sandbox:" + sandbox.Port
	uploadsFolder         = "uploads"
	webAddress            = "http://jamjar-web-tools:8082"
	listenAddressVariable = "JAMJAR_LISTEN_ADDRESS"
	publicURLVariable     = "JAMJAR_PUBLIC_URL"
	shutdownTimeout       = 10 * time.Second
)

type settings struct {
	databasePath   string
	publicURL      string
	sandboxAddress string
	sandboxKey     string
	filterKey      string
	webAddress     string
	masterKey      string
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listener, err := listen(os.Getenv(listenAddressVariable))
	if err != nil {
		logger.Error("jamjar-core could not listen", "error", err)
		os.Exit(1)
	}
	database, helper, web, err := places()
	if err != nil {
		logger.Error("jamjar-core could not start", "error", err)
		os.Exit(1)
	}
	if err := run(ctx, logger, listener, settings{
		databasePath:   database,
		publicURL:      os.Getenv(publicURLVariable),
		sandboxAddress: helper,
		sandboxKey:     os.Getenv(sandbox.KeyVariable),
		filterKey:      os.Getenv(internet.KeyVariable),
		webAddress:     web,
		masterKey:      os.Getenv(secrets.KeyVariable),
	}); err != nil {
		logger.Error("jamjar-core stopped", "error", err)
		os.Exit(1)
	}
}

func listen(address string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", listenAddressVariable, err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		return nil, fmt.Errorf("%s %q must name one address, so that the sandbox's network finds no core port", listenAddressVariable, address)
	}
	return net.Listen("tcp", address)
}

func run(ctx context.Context, logger *slog.Logger, listener net.Listener, settings settings) (err error) {
	publicURL, err := server.ParsePublicURL(settings.publicURL)
	if err != nil {
		return errors.Join(fmt.Errorf("%s: %w", publicURLVariable, err), listener.Close())
	}
	if err := sandbox.CheckKey(settings.sandboxKey); err != nil {
		return errors.Join(err, listener.Close())
	}
	if err := internet.CheckKey(settings.filterKey); err != nil {
		return errors.Join(err, listener.Close())
	}
	vault, err := secrets.New(settings.masterKey)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	database, err := store.Open(ctx, settings.databasePath)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	defer func() { err = errors.Join(err, database.Close()) }()

	models, err := llm.New(ctx, nil, logger)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	defer models.Close()

	keeper, err := providers.Load(ctx, database, vault, models, logger, time.Now)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	classifier := outside.NewClassifier(models, database, logger)
	gate := outside.New(outside.Config{Address: settings.webAddress, Settings: database, Classifier: classifier, Logger: logger})

	machine := sandbox.NewClient(settings.sandboxAddress, settings.sandboxKey)
	files, err := uploads.New(uploads.Config{
		Folder:  filepath.Join(filepath.Dir(settings.databasePath), uploadsFolder),
		Store:   database,
		Sandbox: machine,
		Logger:  logger,
		Now:     time.Now,
	})
	if err != nil {
		return errors.Join(err, listener.Close())
	}

	passes := internet.Issuer{Key: settings.filterKey, Chats: database, Now: time.Now}
	pages := live.NewHub(database, logger)
	defer pages.Close()
	jobs := agent.New(agent.Config{
		Store:   database,
		Model:   models,
		Outside: gate,
		Files:   files,
		OwnSite: guard.SiteName(publicURL.Hostname()),
		Live:    pages,
		Tools:   []agent.Tool{agent.CommandTool(machine, database, passes), agent.OpenSiteTool(database, pages), agent.AskOwnerTool(), agent.SuggestNoteTool(database, pages, time.Now)},
		Logger:  logger,
		Now:     time.Now,
	})
	headingKeeper := headings.New(headings.Config{Store: database, Model: models, Live: pages, Logger: logger, Now: time.Now})
	pageFiles, err := page.Files()
	if err != nil {
		return errors.Join(fmt.Errorf("open the page: %w", err), listener.Close())
	}
	if !page.Built {
		logger.Warn("this core was built without its page and serves a placeholder")
	}
	handler, err := server.New(server.Config{
		Store:     database,
		Logger:    logger,
		PublicURL: publicURL,
		Models:    models,
		Providers: keeper,
		Checker:   classifier,
		Files:     files,
		Headings:  headingKeeper,
		Jobs:      jobs,
		Live:      pages,
		Page:      pageFiles,
		Now:       time.Now,
	})
	if err != nil {
		return errors.Join(err, listener.Close())
	}

	jobsContext, stopJobs := context.WithCancel(ctx)
	jobsStopped := make(chan error, 1)
	go func() { jobsStopped <- jobs.Run(jobsContext) }()
	titleKeeper := titles.New(titles.Config{Store: database, Model: models, Live: pages, Logger: logger})
	var chores sync.WaitGroup
	chores.Go(func() { files.Run(jobsContext) })
	chores.Go(func() { titleKeeper.Run(jobsContext) })
	chores.Go(func() { headingKeeper.Run(jobsContext) })
	defer func() {
		stopJobs()
		chores.Wait()
		if jobsErr := <-jobsStopped; jobsErr != nil {
			err = errors.Join(err, fmt.Errorf("agent loop: %w", jobsErr))
		}
	}()

	httpServer := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: shutdownTimeout,
	}
	serveFailed := make(chan error, 1)
	go func() { serveFailed <- httpServer.Serve(listener) }()
	logger.Info("jamjar-core listening", "address", listener.Addr().String(), "database", settings.databasePath, "public_address", publicURL.String(), "model_providers", models.Providers())

	select {
	case err := <-serveFailed:
		return fmt.Errorf("serve: %w", err)
	case stopped := <-jobsStopped:
		jobsStopped <- stopped
	case <-ctx.Done():
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownContext); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}
