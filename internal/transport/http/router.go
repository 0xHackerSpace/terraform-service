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
	Health       *handler.HealthHandler
	User         *handler.UserHandler
	Organization *handler.OrganizationHandler
	Project      *handler.ProjectHandler
	Workspace    *handler.WorkspaceHandler
	Run          *handler.RunHandler
	VariableSet  *handler.VariableSetHandler
	Module       *handler.ModuleHandler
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
		// Immutable makes every string taken from the request context a copy.
		//
		// Without it, c.Params/c.Query/c.Get return strings pointing into
		// fasthttp's request buffer, which is recycled once the response is
		// written. Any such value stored in an entity that outlives the request
		// — an organization ID read from the path and persisted on a project —
		// is silently overwritten by a later request's bytes. That is a data
		// corruption bug, not a performance detail, so it is closed here once
		// rather than left to per-handler discipline. See ADR-0001.
		Immutable: true,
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
//
// Collections are nested under their parent, because a project only makes sense
// within an organization. Individual resources are addressed by their own ID at
// the top level, so a client holding an ID never has to remember its ancestry.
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

	organizations := v1.Group("/organizations")
	organizations.Get("/", handlers.Organization.List)
	organizations.Post("/", handlers.Organization.Create)
	organizations.Get("/:organization_id", handlers.Organization.Get)
	organizations.Delete("/:organization_id", handlers.Organization.Delete)
	organizations.Get("/:organization_id/projects", handlers.Project.ListByOrganization)
	organizations.Post("/:organization_id/projects", handlers.Project.Create)
	organizations.Get("/:organization_id/variable-sets", handlers.VariableSet.ListByOrganization)
	organizations.Post("/:organization_id/variable-sets", handlers.VariableSet.Create)
	organizations.Get("/:organization_id/modules", handlers.Module.ListByOrganization)
	organizations.Post("/:organization_id/modules", handlers.Module.Create)

	projects := v1.Group("/projects")
	projects.Get("/:project_id", handlers.Project.Get)
	projects.Delete("/:project_id", handlers.Project.Delete)
	projects.Get("/:project_id/workspaces", handlers.Workspace.ListByProject)
	projects.Post("/:project_id/workspaces", handlers.Workspace.Create)

	workspaces := v1.Group("/workspaces")
	workspaces.Get("/:workspace_id", handlers.Workspace.Get)
	workspaces.Delete("/:workspace_id", handlers.Workspace.Delete)
	workspaces.Get("/:workspace_id/runs", handlers.Run.ListByWorkspace)
	workspaces.Post("/:workspace_id/runs", handlers.Run.Create)

	// A run is never deleted: it records what was done to real infrastructure.
	// Its status is the only mutable part, moved through one action endpoint.
	runs := v1.Group("/runs")
	runs.Get("/:run_id", handlers.Run.Get)
	runs.Post("/:run_id/transition", handlers.Run.Transition)

	variableSets := v1.Group("/variable-sets")
	variableSets.Get("/:variable_set_id", handlers.VariableSet.Get)
	variableSets.Delete("/:variable_set_id", handlers.VariableSet.Delete)

	modules := v1.Group("/modules")
	modules.Get("/:module_id", handlers.Module.Get)
	modules.Delete("/:module_id", handlers.Module.Delete)
	modules.Post("/:module_id/versions", handlers.Module.PublishVersion)
}
