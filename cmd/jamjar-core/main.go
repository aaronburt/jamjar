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
	"syscall"
	"time"

	"github.com/aaronburt/jamjar/internal/agent"
	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/server"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	listenAddress     = ":8080"
	databasePath      = "/data/jamjar.db"
	publicURLVariable = "JAMJAR_PUBLIC_URL"
	shutdownTimeout   = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", listenAddress)
	if err != nil {
		logger.Error("jamjar-core could not listen", "address", listenAddress, "error", err)
		os.Exit(1)
	}
	if err := run(ctx, logger, listener, databasePath, os.Getenv(publicURLVariable), llm.ProvidersFromEnv(os.Getenv)); err != nil {
		logger.Error("jamjar-core stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, listener net.Listener, databasePath, rawPublicURL string, providers map[string]llm.Provider) (err error) {
	publicURL, err := server.ParsePublicURL(rawPublicURL)
	if err != nil {
		return errors.Join(fmt.Errorf("%s: %w", publicURLVariable, err), listener.Close())
	}
	database, err := store.Open(ctx, databasePath)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	defer func() { err = errors.Join(err, database.Close()) }()

	models, err := llm.New(ctx, providers, logger)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	defer models.Close()

	jobs := agent.New(agent.Config{Store: database, Model: models, Logger: logger, Now: time.Now})
	handler, err := server.New(server.Config{
		Store:     database,
		Logger:    logger,
		PublicURL: publicURL,
		Providers: models.Providers(),
		Jobs:      jobs,
		Now:       time.Now,
	})
	if err != nil {
		return errors.Join(err, listener.Close())
	}

	jobsContext, stopJobs := context.WithCancel(ctx)
	jobsStopped := make(chan error, 1)
	go func() { jobsStopped <- jobs.Run(jobsContext) }()
	defer func() {
		stopJobs()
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
	logger.Info("jamjar-core listening", "address", listener.Addr().String(), "database", databasePath, "public_address", publicURL.String(), "model_providers", models.Providers())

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
