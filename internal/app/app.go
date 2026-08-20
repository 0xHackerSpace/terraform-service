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

	return &App{
		cfg:    cfg,
		logger: logger,
		server: transporthttp.NewServer(cfg.HTTP, logger, newHandlers()),
	}, nil
}

// newHandlers builds the adapters, the use cases and the handlers. It is a
// separate function because the composition root grows with the system, and one
// place that reads top to bottom beats one that scrolls.
//
// Two kinds of collaborator are threaded through here and nowhere else:
// existence and lookup functions, which let a child use case refuse a reference
// to a parent that is not there, and Dependents, which let a parent refuse a
// deletion that would orphan its children. The domain deliberately enforces
// neither — see ADR-0005.
func newHandlers() transporthttp.Handlers {
	userRepository := memory.NewUserRepository()
	organizationRepository := memory.NewOrganizationRepository()
	projectRepository := memory.NewProjectRepository()
	workspaceRepository := memory.NewWorkspaceRepository()
	runRepository := memory.NewRunRepository()
	variableSetRepository := memory.NewVariableSetRepository()
	moduleRepository := memory.NewModuleRepository()

	userService := service.NewUserService(userRepository, nil, nil)

	organizationService := service.NewOrganizationService(organizationRepository, []service.Dependents{
		{Label: "projects", Count: projectRepository.CountByOrganization},
		{Label: "variable sets", Count: variableSetRepository.CountByOrganization},
		{Label: "modules", Count: moduleRepository.CountByOrganization},
	}, nil, nil)

	projectService := service.NewProjectService(
		projectRepository,
		organizationRepository.Exists,
		[]service.Dependents{{Label: "workspaces", Count: workspaceRepository.CountByProject}},
		nil, nil,
	)

	workspaceService := service.NewWorkspaceService(
		workspaceRepository,
		projectRepository.FindByID,
		[]service.Dependents{{Label: "runs", Count: runRepository.CountByWorkspace}},
		nil, nil,
	)

	runService := service.NewRunService(runRepository, workspaceRepository.FindByID, nil, nil)
	variableSetService := service.NewVariableSetService(variableSetRepository, organizationRepository.Exists, nil, nil)
	moduleService := service.NewModuleService(moduleRepository, organizationRepository.Exists, nil, nil)

	return transporthttp.Handlers{
		// No external dependency is required to serve traffic yet, so /ready
		// registers no checks. Adding a database means passing its ping here.
		Health:       handler.NewHealthHandler(),
		User:         handler.NewUserHandler(userService),
		Organization: handler.NewOrganizationHandler(organizationService),
		Project:      handler.NewProjectHandler(projectService),
		Workspace:    handler.NewWorkspaceHandler(workspaceService),
		Run:          handler.NewRunHandler(runService),
		VariableSet:  handler.NewVariableSetHandler(variableSetService),
		Module:       handler.NewModuleHandler(moduleService),
	}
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
