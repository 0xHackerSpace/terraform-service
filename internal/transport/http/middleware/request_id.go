// Package middleware holds the cross-cutting HTTP concerns: request identity,
// structured access logging and panic recovery.
package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// HeaderRequestID is the header used to propagate the request identifier.
const HeaderRequestID = "X-Request-ID"

// requestIDKey is the key under which the request ID is stored in the Fiber
// context locals.
const requestIDKey = "request_id"

// maxInboundRequestIDLength bounds a client-supplied identifier so it cannot be
// used to inflate logs or response headers.
const maxInboundRequestIDLength = 64

// RequestID assigns an identifier to every request. An inbound X-Request-ID is
// reused when it is present and well-formed, which keeps traces stitched across
// services; otherwise a new UUIDv4 is generated.
func RequestID() fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := sanitizeRequestID(c.Get(HeaderRequestID))
		if id == "" {
			id = uuid.NewString()
		}
		c.Locals(requestIDKey, id)
		c.Set(HeaderRequestID, id)
		return c.Next()
	}
}

// RequestIDFrom returns the identifier assigned to the current request, or an
// empty string when the middleware is not installed.
func RequestIDFrom(c *fiber.Ctx) string {
	if id, ok := c.Locals(requestIDKey).(string); ok {
		return id
	}
	return ""
}

// sanitizeRequestID accepts only short, printable ASCII identifiers. Anything
// else is discarded rather than echoed back, so untrusted input never reaches
// logs or response headers verbatim.
func sanitizeRequestID(raw string) string {
	if raw == "" || len(raw) > maxInboundRequestIDLength {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		isAllowed := (ch >= 'a' && ch <= 'z') ||
			(ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.'
		if !isAllowed {
			return ""
		}
	}
	return raw
}
