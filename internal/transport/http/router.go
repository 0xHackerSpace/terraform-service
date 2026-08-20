// Package http is the HTTP adapter of the application. It is the only place
// that imports Fiber.
package http

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/config"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/handler"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/middleware"
)

// Handlers groups everything the router needs to mount the API. Adding a
// resource means adding a field here and a route below.
type Handlers struct {
	Health *handler.HealthHandler
	User   *handler.UserHandler
}

// NewServer builds a configured Fiber app with the middleware chain and the
// routes mounted. It does not start listening: lifecycle is the caller's
// concern.
func NewServer(cfg config.HTTPConfig, logger *slog.Logger, handlers Handlers) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:               "terraform-service",
		ErrorHandler:          errorHandler(logger),
		ReadTimeout:           cfg.ReadTimeout,
		WriteTimeout:          cfg.WriteTimeout,
		IdleTimeout:           cfg.IdleTimeout,
		BodyLimit:             cfg.BodyLimit,
		DisableStartupMessage: true,
		// The framework banner and version are internal detail.
		ServerHeader: "",
	})

	// Order matters: request identity first, then logging (which needs the ID),
	// then recovery, so a panic is still logged with its request_id.
	app.Use(middleware.RequestID())
	app.Use(middleware.Logging(logger))
	app.Use(middleware.Recovery(logger))
	app.Use(middleware.SecureHeaders())

	registerRoutes(app, handlers)
	return app
}

// registerRoutes mounts the operational endpoints and the versioned API. The
// version lives in the route prefix only: no internal package is named after it.
func registerRoutes(app *fiber.App, handlers Handlers) {
	// Operational endpoints stay outside /api/v1: they are part of the runtime
	// contract with the orchestrator, not of the public API.
	app.Get("/health", handlers.Health.Live)
	app.Get("/ready", handlers.Health.Ready)

	v1 := app.Group("/api/v1")

	// Authentication middleware belongs here, applied to v1 only, when it is
	// introduced: v1.Use(middleware.Authenticate(...)).
	users := v1.Group("/users")
	users.Get("/", handlers.User.List)
	users.Post("/", handlers.User.Create)
	users.Get("/:id", handlers.User.Get)
	users.Delete("/:id", handlers.User.Delete)
}
