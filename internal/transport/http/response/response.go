// Package response defines the wire format shared by every HTTP handler:
// success payloads and the standard error envelope.
package response

import "github.com/gofiber/fiber/v2"

// ErrorBody is the machine-readable description of a failure.
type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
	// Details carries per-field context (e.g. which field failed validation).
	// It is omitted when empty and never contains internal diagnostics.
	Details map[string]string `json:"details,omitempty"`
}

// ErrorResponse is the single error envelope returned by the API.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

// JSON writes a success payload with the given status code.
func JSON(c *fiber.Ctx, status int, payload any) error {
	return c.Status(status).JSON(payload)
}

// NoContent terminates the request with 204 and an empty body.
func NoContent(c *fiber.Ctx) error {
	return c.SendStatus(fiber.StatusNoContent)
}

// Error writes the standard error envelope. It is called by the centralized
// error handler; handlers themselves simply return errors.
func Error(c *fiber.Ctx, status int, code, message, requestID string, details map[string]string) error {
	return c.Status(status).JSON(ErrorResponse{
		Error: ErrorBody{
			Code:      code,
			Message:   message,
			RequestID: requestID,
			Details:   details,
		},
	})
}
