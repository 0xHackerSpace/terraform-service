package middleware

import "github.com/gofiber/fiber/v2"

// SecureHeaders sets conservative response headers for a JSON API. The API
// serves no HTML, so a restrictive CSP and a nosniff policy cost nothing and
// remove a class of browser-side surprises.
func SecureHeaders() fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
		c.Set(fiber.HeaderXFrameOptions, "DENY")
		c.Set(fiber.HeaderReferrerPolicy, "no-referrer")
		c.Set(fiber.HeaderContentSecurityPolicy, "default-src 'none'; frame-ancestors 'none'")
		return c.Next()
	}
}
