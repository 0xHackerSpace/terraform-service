package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/observability"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// Logging emits one structured access log per request and puts a
// request-scoped logger into the request context, so downstream layers log with
// the same request_id without knowing anything about HTTP.
func Logging(logger *slog.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()

		requestLogger := logger.With(slog.String("request_id", RequestIDFrom(c)))
		c.SetUserContext(observability.ContextWithLogger(c.UserContext(), requestLogger))

		err := c.Next()

		// Fiber runs the ErrorHandler above this middleware, so on the error
		// path the response status has not been written yet. The status is
		// derived from the error with the same mapping the handler applies,
		// otherwise every failure would be logged as the default 200.
		status := c.Response().StatusCode()
		if err != nil {
			status, _, _, _ = response.Classify(err)
		}

		duration := time.Since(start)
		attrs := []any{
			slog.String("method", c.Method()),
			slog.String("path", c.Path()),
			slog.Int("status", status),
			slog.Float64("duration_ms", float64(duration.Microseconds())/1000),
			slog.String("client_ip", c.IP()),
		}
		if err != nil {
			// The cause is internal detail: it is logged, never returned.
			attrs = append(attrs, slog.String("error", err.Error()))
		}

		switch {
		case status >= fiber.StatusInternalServerError:
			requestLogger.Error("http request", attrs...)
		case status >= fiber.StatusBadRequest:
			requestLogger.Warn("http request", attrs...)
		default:
			requestLogger.Info("http request", attrs...)
		}

		return err
	}
}
