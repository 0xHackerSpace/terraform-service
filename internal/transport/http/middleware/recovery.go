package middleware

import (
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/observability"
)

// Recovery converts a panic into an ordinary error so the centralized error
// handler can answer with 500. The stack trace is logged and never returned to
// the client.
func Recovery(logger *slog.Logger) fiber.Handler {
	return func(c *fiber.Ctx) (err error) {
		defer func() {
			if r := recover(); r != nil {
				observability.LoggerFromContext(c.UserContext(), logger).Error(
					"recovered from panic",
					slog.Any("panic", r),
					slog.String("method", c.Method()),
					slog.String("path", c.Path()),
					slog.String("request_id", RequestIDFrom(c)),
					slog.String("stack", string(debug.Stack())),
				)
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return c.Next()
	}
}
