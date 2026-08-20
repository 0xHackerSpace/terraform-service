package app_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/app"
	"github.com/0xhackerspace/terraform-service/internal/config"
)

func testConfig() config.Config {
	return config.Config{
		Environment: config.EnvDevelopment,
		HTTP: config.HTTPConfig{
			// Port 0 asks the kernel for a free port, so the test never
			// collides with a busy one.
			Host:            "127.0.0.1",
			Port:            0,
			ReadTimeout:     time.Second,
			WriteTimeout:    time.Second,
			IdleTimeout:     time.Second,
			ShutdownTimeout: 5 * time.Second,
			BodyLimit:       1 << 20,
		},
		Log: config.LogConfig{Level: "error", Format: "json"},
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestNewRequiresALogger(t *testing.T) {
	t.Parallel()

	if _, err := app.New(testConfig(), nil); err == nil {
		t.Fatal("error = nil, want an error when the logger is missing")
	}
}

func TestNewWiresTheHTTPStack(t *testing.T) {
	t.Parallel()

	application, err := app.New(testConfig(), discardLogger())
	if err != nil {
		t.Fatalf("build application: %v", err)
	}

	res, err := application.Server().Test(httptest.NewRequest(http.MethodGet, "/health", nil), -1)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
}

func TestRunShutsDownGracefullyOnContextCancellation(t *testing.T) {
	t.Parallel()

	application, err := app.New(testConfig(), discardLogger())
	if err != nil {
		t.Fatalf("build application: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- application.Run(ctx) }()

	// Give the listener a moment to bind before asking it to stop.
	time.Sleep(100 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v, want a clean shutdown", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after the context was cancelled")
	}
}

func TestRunReturnsListenErrors(t *testing.T) {
	t.Parallel()

	cfg := testConfig()
	// An unassignable address fails to bind regardless of process privileges,
	// which keeps this deterministic in CI and in containers running as root.
	cfg.HTTP.Host = "203.0.113.1"
	cfg.HTTP.Port = 8080

	application, err := app.New(cfg, discardLogger())
	if err != nil {
		t.Fatalf("build application: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := application.Run(ctx); err == nil {
		t.Fatal("Run returned nil, want the listen error to be surfaced")
	}
}
