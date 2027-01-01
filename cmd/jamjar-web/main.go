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

	"github.com/aaronburt/jamjar/internal/guard"
	"github.com/aaronburt/jamjar/internal/web"
)

const (
	toolsAddress      = "jamjar-web-tools:8082"
	guardAddress      = "jamjar-web-guard:8083"
	browserAddress    = "http://jamjar-browser:9222"
	searchAddress     = "http://jamjar-searxng:8080"
	version           = "1"
	readHeaderTimeout = 10 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("jamjar-web stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	tools := web.NewTools(web.Config{
		Version: version,
		Search:  web.NewSearcher(searchAddress).Search,
		Read:    web.NewBrowser(browserAddress, "http://"+guardAddress).Read,
		Logger:  logger,
	})
	failed := make(chan error, 2)
	for address, handler := range map[string]http.Handler{
		toolsAddress: tools,
		guardAddress: guard.New(guard.Config{Allowed: guard.IsPublic, Logger: logger}),
	} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return fmt.Errorf("listen on %s: %w", address, err)
		}
		server := &http.Server{Handler: handler, ReadHeaderTimeout: readHeaderTimeout}
		defer func() { _ = server.Close() }()
		go func() {
			if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
				failed <- err
			}
		}()
		logger.Info("jamjar-web listening", "address", address)
	}
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		return nil
	}
}
