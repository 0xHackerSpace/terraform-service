// Package handler adapts HTTP requests to application use cases. Fiber types
// stop here: nothing below this package imports the framework.
package handler

import (
	"context"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// ReadinessCheck reports whether one dependency is ready to serve traffic.
// Adapters (database, cache, queue) register one of these each; today the list
// is empty and /ready answers on liveness alone.
type ReadinessCheck struct {
	Name  string
	Check func(ctx context.Context) error
}

// HealthHandler serves the liveness and readiness endpoints.
type HealthHandler struct {
	checks []ReadinessCheck
}

// NewHealthHandler wires a HealthHandler with the given readiness checks.
func NewHealthHandler(checks ...ReadinessCheck) *HealthHandler {
	return &HealthHandler{checks: checks}
}

type healthResponse struct {
	Status string `json:"status"`
}

type readinessResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

// Live answers GET /health. It reports that the process is running and must not
// depend on any external system: a failing dependency is not a reason to
// restart the container.
func (h *HealthHandler) Live(c *fiber.Ctx) error {
	return response.JSON(c, fiber.StatusOK, healthResponse{Status: "ok"})
}

// Ready answers GET /ready. It runs every registered readiness check and
// answers 503 when any of them fails.
func (h *HealthHandler) Ready(c *fiber.Ctx) error {
	ctx := c.UserContext()

	status := fiber.StatusOK
	body := readinessResponse{Status: "ok"}

	for _, check := range h.checks {
		if err := check.Check(ctx); err != nil {
			if body.Checks == nil {
				body.Checks = make(map[string]string, len(h.checks))
			}
			// Only the check name and a fixed label are exposed; the cause is
			// internal detail.
			body.Checks[check.Name] = "unavailable"
			body.Status = "unavailable"
			status = fiber.StatusServiceUnavailable
			continue
		}
		if body.Checks == nil {
			body.Checks = make(map[string]string, len(h.checks))
		}
		body.Checks[check.Name] = "ok"
	}

	return response.JSON(c, status, body)
}
