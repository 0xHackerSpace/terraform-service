// Package observability wires the process-wide telemetry primitives. Today that
// is structured logging; metrics and tracing adapters belong here as well when
// they are introduced.
package observability

import (
	"context"
	"io"
	"log/slog"

	"github.com/0xhackerspace/terraform-service/internal/config"
)

// contextKey is unexported so no other package can collide with our keys.
type contextKey struct{ name string }

var loggerKey = &contextKey{name: "logger"}

// NewLogger builds the application logger from the validated configuration.
// The returned logger is passed explicitly to the components that need it; the
// project deliberately avoids a package-level global logger.
func NewLogger(cfg config.LogConfig, w io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(cfg.Level)}

	var handler slog.Handler
	if cfg.Format == "text" {
		handler = slog.NewTextHandler(w, opts)
	} else {
		handler = slog.NewJSONHandler(w, opts)
	}
	return slog.New(handler)
}

func parseLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// ContextWithLogger returns a context carrying the given logger, so that
// per-request fields (request_id, …) travel with the request across layers.
func ContextWithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, logger)
}

// LoggerFromContext returns the logger stored in ctx, or fallback when the
// context carries none. fallback may be nil, in which case slog.Default is used.
func LoggerFromContext(ctx context.Context, fallback *slog.Logger) *slog.Logger {
	if logger, ok := ctx.Value(loggerKey).(*slog.Logger); ok && logger != nil {
		return logger
	}
	if fallback != nil {
		return fallback
	}
	return slog.Default()
}
