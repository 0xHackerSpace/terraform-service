package observability_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/0xhackerspace/terraform-service/internal/config"
	"github.com/0xhackerspace/terraform-service/internal/observability"
)

func TestNewLoggerRespectsTheConfiguredLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		level      string
		wantLevels []string
		denyLevels []string
	}{
		{
			name:       "debug emits everything",
			level:      "debug",
			wantLevels: []string{"DEBUG", "INFO", "WARN", "ERROR"},
		},
		{
			name:       "info drops debug",
			level:      "info",
			wantLevels: []string{"INFO", "WARN", "ERROR"},
			denyLevels: []string{"DEBUG"},
		},
		{
			name:       "warn keeps warn and error",
			level:      "warn",
			wantLevels: []string{"WARN", "ERROR"},
			denyLevels: []string{"DEBUG", "INFO"},
		},
		{
			name:       "error keeps only error",
			level:      "error",
			wantLevels: []string{"ERROR"},
			denyLevels: []string{"DEBUG", "INFO", "WARN"},
		},
		{
			name:       "an unknown level falls back to info",
			level:      "nonsense",
			wantLevels: []string{"INFO"},
			denyLevels: []string{"DEBUG"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			logger := observability.NewLogger(config.LogConfig{Level: tt.level, Format: "json"}, &buf)

			logger.Debug("debug message")
			logger.Info("info message")
			logger.Warn("warn message")
			logger.Error("error message")

			out := buf.String()
			for _, level := range tt.wantLevels {
				if !strings.Contains(out, `"level":"`+level+`"`) {
					t.Errorf("output is missing a %s record: %s", level, out)
				}
			}
			for _, level := range tt.denyLevels {
				if strings.Contains(out, `"level":"`+level+`"`) {
					t.Errorf("output should not contain a %s record: %s", level, out)
				}
			}
		})
	}
}

func TestNewLoggerFormats(t *testing.T) {
	t.Parallel()

	t.Run("json is parseable", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		observability.NewLogger(config.LogConfig{Level: "info", Format: "json"}, &buf).
			Info("hello", slog.String("key", "value"))

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("decode: %v (output %s)", err, buf.String())
		}
		if entry["msg"] != "hello" || entry["key"] != "value" {
			t.Errorf("entry = %v, want the message and attribute", entry)
		}
	})

	t.Run("text is key=value", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		observability.NewLogger(config.LogConfig{Level: "info", Format: "text"}, &buf).
			Info("hello", slog.String("key", "value"))

		out := buf.String()
		if !strings.Contains(out, "key=value") || !strings.Contains(out, "msg=hello") {
			t.Errorf("output = %q, want text formatting", out)
		}
	})
}

func TestLoggerContextRoundTrip(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := observability.NewLogger(config.LogConfig{Level: "info", Format: "json"}, &buf).
		With(slog.String("request_id", "req-1"))

	ctx := observability.ContextWithLogger(context.Background(), logger)

	observability.LoggerFromContext(ctx, nil).Info("carried")
	if !strings.Contains(buf.String(), `"request_id":"req-1"`) {
		t.Errorf("output = %s, want the context logger's attributes", buf.String())
	}
}

func TestLoggerFromContextFallbacks(t *testing.T) {
	t.Parallel()

	fallback := observability.NewLogger(config.LogConfig{Level: "info", Format: "json"}, io.Discard)

	if got := observability.LoggerFromContext(context.Background(), fallback); got != fallback {
		t.Error("an empty context must yield the supplied fallback")
	}
	if got := observability.LoggerFromContext(context.Background(), nil); got != slog.Default() {
		t.Error("a nil fallback must yield slog.Default()")
	}

	// A context carrying a nil logger must not shadow the fallback.
	ctx := observability.ContextWithLogger(context.Background(), nil)
	if got := observability.LoggerFromContext(ctx, fallback); got != fallback {
		t.Error("a nil logger in the context must fall back")
	}
}
