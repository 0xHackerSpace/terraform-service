// Package app is the composition root: it wires the concrete adapters into the
// use cases and owns the lifecycle of the process. It is the only package that
// knows every other package.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/config"
	"github.com/0xhackerspace/terraform-service/internal/repository/memory"
	"github.com/0xhackerspace/terraform-service/internal/service"
	transporthttp "github.com/0xhackerspace/terraform-service/internal/transport/http"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/handler"
)

// App holds the assembled application and its runtime dependencies.
type App struct {
	cfg    config.Config
	logger *slog.Logger
	server *fiber.App
}

// New wires the application. Dependencies are constructed explicitly, from the
// innermost adapter outwards; there is no DI container.
func New(cfg config.Config, logger *slog.Logger) (*App, error) {
	if logger == nil {
		return nil, errors.New("app: logger must not be nil")
	}

	userRepository := memory.NewUserRepository()
	userService := service.NewUserService(userRepository, nil, nil)

	handlers := transporthttp.Handlers{
		// No external dependency is required to serve traffic yet, so /ready
		// registers no checks. Adding a database means passing its ping here.
		Health: handler.NewHealthHandler(),
		User:   handler.NewUserHandler(userService),
	}

	return &App{
		cfg:    cfg,
		logger: logger,
		server: transporthttp.NewServer(cfg.HTTP, logger, handlers),
	}, nil
}

// Server exposes the underlying Fiber app. It exists for tests, which drive the
// application through app.Test rather than over a real socket.
func (a *App) Server() *fiber.App { return a.server }

// Run starts the HTTP server and blocks until ctx is cancelled, then shuts the
// server down gracefully: it stops accepting connections, lets in-flight
// requests finish within the configured timeout and releases resources.
func (a *App) Run(ctx context.Context) error {
	serverErr := make(chan error, 1)

	go func() {
		a.logger.Info("http server listening",
			slog.String("address", a.cfg.HTTP.Address()),
			slog.String("environment", a.cfg.Environment),
		)
		if err := a.server.Listen(a.cfg.HTTP.Address()); err != nil {
			serverErr <- fmt.Errorf("http server: %w", err)
			return
		}
		serverErr <- nil
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		a.logger.Info("shutdown signal received, draining requests",
			slog.String("timeout", a.cfg.HTTP.ShutdownTimeout.String()),
		)
	}

	if err := a.server.ShutdownWithTimeout(a.cfg.HTTP.ShutdownTimeout); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	// Drain the goroutine so Listen's result is not lost.
	if err := <-serverErr; err != nil {
		return err
	}

	a.logger.Info("shutdown complete")
	return nil
}
