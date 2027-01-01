package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aaronburt/jamjar/internal/filter"
	"github.com/aaronburt/jamjar/internal/guard"
	"github.com/aaronburt/jamjar/internal/internet"
)

const (
	publicURLVariable = "JAMJAR_PUBLIC_URL"
	readHeaderTimeout = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger, os.Getenv(internet.KeyVariable), os.Getenv(publicURLVariable)); err != nil {
		logger.Error("jamjar-filter stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, key, publicURL string) error {
	if err := internet.CheckKey(key); err != nil {
		return err
	}
	own, err := url.Parse(publicURL)
	if err != nil || own.Hostname() == "" {
		return fmt.Errorf("%s must be JamJar's own address", publicURLVariable)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", internet.FilterAddress)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", internet.FilterAddress, err)
	}
	server := &http.Server{
		Handler: filter.New(filter.Config{
			Key:     key,
			OwnSite: guard.SiteName(own.Hostname()),
			Look:    net.DefaultResolver.LookupNetIP,
			Logger:  logger,
			Now:     time.Now,
		}),
		ReadHeaderTimeout: readHeaderTimeout,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	logger.Info("jamjar-filter listening", "address", internet.FilterAddress)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	if err := server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
