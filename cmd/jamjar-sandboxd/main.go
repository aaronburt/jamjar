package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aaronburt/jamjar/internal/sandbox"
	"github.com/aaronburt/jamjar/internal/sandboxd"
)

const (
	jobsFolder        = "/jobs"
	readHeaderTimeout = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger, os.Getenv(sandbox.KeyVariable)); err != nil {
		logger.Error("jamjar-sandboxd stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, key string) error {
	if err := sandbox.CheckKey(key); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	helper := &http.Server{
		Addr: ":" + sandbox.Port,
		Handler: sandboxd.New(sandboxd.Config{
			Key:            key,
			JobsFolder:     jobsFolder,
			CommandTimeout: sandbox.CommandTimeout,
			MaxOutput:      sandbox.MaxOutput,
			Logger:         logger,
		}),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	failed := make(chan error, 1)
	go func() { failed <- helper.ListenAndServe() }()
	logger.Info("jamjar-sandboxd listening", "address", helper.Addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	if err := helper.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
