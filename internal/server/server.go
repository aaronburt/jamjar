package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
)

type Database interface {
	Ping(ctx context.Context) error
}

func New(database Database, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := database.Ping(r.Context()); err != nil {
			logger.ErrorContext(r.Context(), "health check failed", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			writeLine(r.Context(), logger, w, "database unavailable")
			return
		}
		writeLine(r.Context(), logger, w, "ok")
	})
	return mux
}

func writeLine(ctx context.Context, logger *slog.Logger, w io.Writer, line string) {
	if _, err := io.WriteString(w, line+"\n"); err != nil {
		logger.ErrorContext(ctx, "write response failed", "error", err)
	}
}
