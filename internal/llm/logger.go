package llm

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/maximhq/bifrost/core/schemas"
)

type bifrostLogger struct {
	logger *slog.Logger
}

func (l *bifrostLogger) Debug(message string, args ...any) {
	l.log(slog.LevelDebug, message, args)
}

func (l *bifrostLogger) Info(message string, args ...any) {
	l.log(slog.LevelInfo, message, args)
}

func (l *bifrostLogger) Warn(message string, args ...any) {
	l.log(slog.LevelWarn, message, args)
}

func (l *bifrostLogger) Error(message string, args ...any) {
	l.log(slog.LevelError, message, args)
}

func (l *bifrostLogger) Fatal(message string, args ...any) {
	l.log(slog.LevelError, message, args)
}

func (l *bifrostLogger) SetLevel(schemas.LogLevel) {}

func (l *bifrostLogger) SetOutputType(schemas.LoggerOutputType) {}

func (l *bifrostLogger) LogHTTPRequest(level schemas.LogLevel, message string) schemas.LogEventBuilder {
	return &logEvent{logger: l.logger, level: slogLevel(level), message: message}
}

func (l *bifrostLogger) log(level slog.Level, message string, args []any) {
	if len(args) > 0 {
		message = fmt.Sprintf(message, args...)
	}
	l.logger.Log(context.Background(), level, message, "source", "bifrost")
}

func slogLevel(level schemas.LogLevel) slog.Level {
	switch level {
	case schemas.LogLevelDebug:
		return slog.LevelDebug
	case schemas.LogLevelInfo:
		return slog.LevelInfo
	case schemas.LogLevelWarn:
		return slog.LevelWarn
	default:
		return slog.LevelError
	}
}

type logEvent struct {
	logger  *slog.Logger
	level   slog.Level
	message string
	fields  []any
}

func (e *logEvent) Str(key, value string) schemas.LogEventBuilder {
	e.fields = append(e.fields, key, value)
	return e
}

func (e *logEvent) Int(key string, value int) schemas.LogEventBuilder {
	e.fields = append(e.fields, key, value)
	return e
}

func (e *logEvent) Int64(key string, value int64) schemas.LogEventBuilder {
	e.fields = append(e.fields, key, value)
	return e
}

func (e *logEvent) Send() {
	e.logger.Log(context.Background(), e.level, e.message, append(e.fields, "source", "bifrost")...)
}
