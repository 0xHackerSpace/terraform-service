// Package config is the single place where the process reads its environment.
// No other package may call os.Getenv: configuration is loaded once at startup,
// validated, and passed explicitly to the components that need it.
package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment names recognised by the application.
const (
	EnvDevelopment = "development"
	EnvStaging     = "staging"
	EnvProduction  = "production"
)

// Config is the fully validated configuration of the process.
type Config struct {
	Environment string
	HTTP        HTTPConfig
	Log         LogConfig
}

// HTTPConfig holds the settings of the HTTP transport layer.
type HTTPConfig struct {
	Host            string
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	// BodyLimit is the maximum accepted request body size, in bytes.
	BodyLimit int
}

// Address returns the host:port the server binds to.
func (c HTTPConfig) Address() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// LogConfig holds the settings of the structured logger.
type LogConfig struct {
	// Level is one of: debug, info, warn, error.
	Level string
	// Format is one of: json, text.
	Format string
}

// IsProduction reports whether the process runs with production semantics.
func (c Config) IsProduction() bool { return c.Environment == EnvProduction }

// Load reads the configuration from the environment, applies defaults and
// validates the result. It fails fast: an invalid configuration is a startup
// error, never a runtime surprise.
func Load() (Config, error) {
	cfg := Config{
		Environment: getString("APP_ENV", EnvDevelopment),
		Log: LogConfig{
			Level:  strings.ToLower(getString("LOG_LEVEL", "info")),
			Format: strings.ToLower(getString("LOG_FORMAT", "json")),
		},
	}

	var errs []error
	port, err := getInt("HTTP_PORT", 8080)
	errs = append(errs, err)
	bodyLimit, err := getInt("HTTP_BODY_LIMIT_BYTES", 1<<20) // 1 MiB
	errs = append(errs, err)
	readTimeout, err := getDuration("HTTP_READ_TIMEOUT", 10*time.Second)
	errs = append(errs, err)
	writeTimeout, err := getDuration("HTTP_WRITE_TIMEOUT", 10*time.Second)
	errs = append(errs, err)
	idleTimeout, err := getDuration("HTTP_IDLE_TIMEOUT", 60*time.Second)
	errs = append(errs, err)
	shutdownTimeout, err := getDuration("HTTP_SHUTDOWN_TIMEOUT", 15*time.Second)
	errs = append(errs, err)

	cfg.HTTP = HTTPConfig{
		Host:            getString("HTTP_HOST", "0.0.0.0"),
		Port:            port,
		ReadTimeout:     readTimeout,
		WriteTimeout:    writeTimeout,
		IdleTimeout:     idleTimeout,
		ShutdownTimeout: shutdownTimeout,
		BodyLimit:       bodyLimit,
	}

	if err := errors.Join(append(errs, cfg.validate())...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	var errs []error

	switch c.Environment {
	case EnvDevelopment, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV: must be one of %s, %s, %s (got %q)",
			EnvDevelopment, EnvStaging, EnvProduction, c.Environment))
	}

	if c.HTTP.Host == "" {
		errs = append(errs, errors.New("HTTP_HOST: must not be empty"))
	}
	if c.HTTP.Port < 1 || c.HTTP.Port > 65535 {
		errs = append(errs, fmt.Errorf("HTTP_PORT: must be between 1 and 65535 (got %d)", c.HTTP.Port))
	}
	if c.HTTP.BodyLimit <= 0 {
		errs = append(errs, fmt.Errorf("HTTP_BODY_LIMIT_BYTES: must be positive (got %d)", c.HTTP.BodyLimit))
	}
	for name, d := range map[string]time.Duration{
		"HTTP_READ_TIMEOUT":     c.HTTP.ReadTimeout,
		"HTTP_WRITE_TIMEOUT":    c.HTTP.WriteTimeout,
		"HTTP_IDLE_TIMEOUT":     c.HTTP.IdleTimeout,
		"HTTP_SHUTDOWN_TIMEOUT": c.HTTP.ShutdownTimeout,
	} {
		if d <= 0 {
			errs = append(errs, fmt.Errorf("%s: must be a positive duration (got %s)", name, d))
		}
	}

	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("LOG_LEVEL: must be one of debug, info, warn, error (got %q)", c.Log.Level))
	}
	switch c.Log.Format {
	case "json", "text":
	default:
		errs = append(errs, fmt.Errorf("LOG_FORMAT: must be one of json, text (got %q)", c.Log.Format))
	}

	return errors.Join(errs...)
}

func getString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func getInt(key string, fallback int) (int, error) {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("%s: must be an integer (got %q)", key, raw)
	}
	return v, nil
}

func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	v, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("%s: must be a duration such as 10s or 1m (got %q)", key, raw)
	}
	return v, nil
}
