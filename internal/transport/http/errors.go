package http

import (
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/observability"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/middleware"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// errorHandler is the single place that turns an application error into an HTTP
// response. Handlers return errors; they never format failures themselves. The
// error-to-status mapping lives in response.Classify.
func errorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		status, code, message, details := response.Classify(err)

		if status >= fiber.StatusInternalServerError {
			// Only the internal log carries the cause; the client gets none of it.
			observability.LoggerFromContext(c.UserContext(), logger).Error(
				"unhandled error",
				slog.String("error", err.Error()),
				slog.String("method", c.Method()),
				slog.String("path", c.Path()),
				slog.String("request_id", middleware.RequestIDFrom(c)),
			)
		}

		return response.Error(c, status, code, message, middleware.RequestIDFrom(c), details)
	}
}
