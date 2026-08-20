package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/config"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantErr     bool
		errContains string
		assert      func(t *testing.T, cfg config.Config)
	}{
		{
			name: "defaults are applied when nothing is set",
			env:  map[string]string{},
			assert: func(t *testing.T, cfg config.Config) {
				if cfg.Environment != config.EnvDevelopment {
					t.Errorf("environment = %q, want %q", cfg.Environment, config.EnvDevelopment)
				}
				if cfg.HTTP.Address() != "0.0.0.0:8080" {
					t.Errorf("address = %q, want %q", cfg.HTTP.Address(), "0.0.0.0:8080")
				}
				if cfg.Log.Level != "info" || cfg.Log.Format != "json" {
					t.Errorf("log = %+v, want info/json", cfg.Log)
				}
				if cfg.HTTP.BodyLimit != 1<<20 {
					t.Errorf("body limit = %d, want %d", cfg.HTTP.BodyLimit, 1<<20)
				}
			},
		},
		{
			name: "environment overrides defaults",
			env: map[string]string{
				"APP_ENV":               "production",
				"HTTP_HOST":             "127.0.0.1",
				"HTTP_PORT":             "9090",
				"LOG_LEVEL":             "DEBUG",
				"LOG_FORMAT":            "text",
				"HTTP_READ_TIMEOUT":     "3s",
				"HTTP_SHUTDOWN_TIMEOUT": "45s",
			},
			assert: func(t *testing.T, cfg config.Config) {
				if !cfg.IsProduction() {
					t.Error("IsProduction() = false, want true")
				}
				if cfg.HTTP.Address() != "127.0.0.1:9090" {
					t.Errorf("address = %q, want %q", cfg.HTTP.Address(), "127.0.0.1:9090")
				}
				if cfg.Log.Level != "debug" {
					t.Errorf("log level = %q, want %q (case must be normalised)", cfg.Log.Level, "debug")
				}
				if cfg.HTTP.ReadTimeout != 3*time.Second {
					t.Errorf("read timeout = %s, want 3s", cfg.HTTP.ReadTimeout)
				}
				if cfg.HTTP.ShutdownTimeout != 45*time.Second {
					t.Errorf("shutdown timeout = %s, want 45s", cfg.HTTP.ShutdownTimeout)
				}
			},
		},
		{
			name:        "rejects an unknown environment",
			env:         map[string]string{"APP_ENV": "prod"},
			wantErr:     true,
			errContains: "APP_ENV",
		},
		{
			name:        "rejects a non-numeric port",
			env:         map[string]string{"HTTP_PORT": "http"},
			wantErr:     true,
			errContains: "HTTP_PORT",
		},
		{
			name:        "rejects an out-of-range port",
			env:         map[string]string{"HTTP_PORT": "70000"},
			wantErr:     true,
			errContains: "HTTP_PORT",
		},
		{
			name:        "rejects an unparsable duration",
			env:         map[string]string{"HTTP_READ_TIMEOUT": "ten seconds"},
			wantErr:     true,
			errContains: "HTTP_READ_TIMEOUT",
		},
		{
			name:        "rejects a non-positive duration",
			env:         map[string]string{"HTTP_SHUTDOWN_TIMEOUT": "0s"},
			wantErr:     true,
			errContains: "HTTP_SHUTDOWN_TIMEOUT",
		},
		{
			name:        "rejects an unknown log level",
			env:         map[string]string{"LOG_LEVEL": "verbose"},
			wantErr:     true,
			errContains: "LOG_LEVEL",
		},
		{
			name:        "rejects an unknown log format",
			env:         map[string]string{"LOG_FORMAT": "xml"},
			wantErr:     true,
			errContains: "LOG_FORMAT",
		},
		{
			name:        "reports every invalid variable at once",
			env:         map[string]string{"APP_ENV": "nope", "LOG_LEVEL": "nope"},
			wantErr:     true,
			errContains: "LOG_LEVEL",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv forbids parallel subtests, which is what we want here.
			for _, key := range []string{
				"APP_ENV", "HTTP_HOST", "HTTP_PORT", "LOG_LEVEL", "LOG_FORMAT",
				"HTTP_READ_TIMEOUT", "HTTP_WRITE_TIMEOUT", "HTTP_IDLE_TIMEOUT",
				"HTTP_SHUTDOWN_TIMEOUT", "HTTP_BODY_LIMIT_BYTES",
			} {
				t.Setenv(key, "")
			}
			for key, value := range tt.env {
				t.Setenv(key, value)
			}

			cfg, err := config.Load()

			if tt.wantErr {
				if err == nil {
					t.Fatalf("error = nil, want an error mentioning %q", tt.errContains)
				}
				if !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("error = %q, want it to mention %q", err, tt.errContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.assert(t, cfg)
		})
	}
}

func TestLoadReportsEveryInvalidVariable(t *testing.T) {
	t.Setenv("APP_ENV", "nope")
	t.Setenv("HTTP_PORT", "0")
	t.Setenv("LOG_FORMAT", "xml")

	_, err := config.Load()
	if err == nil {
		t.Fatal("error = nil, want a combined validation error")
	}
	for _, want := range []string{"APP_ENV", "HTTP_PORT", "LOG_FORMAT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to mention %q", err, want)
		}
	}
}
