package response

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// Error codes returned in the error envelope. They are part of the public API
// contract: clients may branch on them, so they must stay stable.
const (
	CodeNotFound         = "NOT_FOUND"
	CodeAlreadyExists    = "ALREADY_EXISTS"
	CodeConflict         = "CONFLICT"
	CodeInvalidInput     = "INVALID_INPUT"
	CodeBadRequest       = "BAD_REQUEST"
	CodePayloadTooLarge  = "PAYLOAD_TOO_LARGE"
	CodeMethodNotAllowed = "METHOD_NOT_ALLOWED"
	CodeInternal         = "INTERNAL_ERROR"
)

// Classify maps an application error onto the wire representation of a failure.
// It lives here, next to the envelope it feeds, because two callers need it:
// the centralized error handler, which writes the response, and the logging
// middleware, which must know the resulting status before Fiber has written it.
//
// Mapping: ErrNotFound -> 404, ErrInvalidInput -> 400, ErrAlreadyExists -> 409,
// ErrConflict -> 409, *fiber.Error -> its own status, anything else -> 500 with
// a generic message.
func Classify(err error) (status int, code, message string, details map[string]string) {
	var validationErr *domain.ValidationError
	if errors.As(err, &validationErr) {
		return fiber.StatusBadRequest, CodeInvalidInput, "invalid input",
			map[string]string{validationErr.Field: validationErr.Message}
	}

	switch {
	case errors.Is(err, domain.ErrNotFound):
		return fiber.StatusNotFound, CodeNotFound, "resource not found", nil
	case errors.Is(err, domain.ErrAlreadyExists):
		return fiber.StatusConflict, CodeAlreadyExists, "resource already exists", nil
	case errors.Is(err, domain.ErrConflict):
		return fiber.StatusConflict, CodeConflict, "resource is not in a state that allows this operation", nil
	case errors.Is(err, domain.ErrInvalidInput):
		return fiber.StatusBadRequest, CodeInvalidInput, "invalid input", nil
	}

	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return fiberErr.Code, fiberErrorCode(fiberErr.Code), fiberErrorMessage(fiberErr), nil
	}

	// Unknown failure: never leak the cause to the client.
	return fiber.StatusInternalServerError, CodeInternal, "internal server error", nil
}

func fiberErrorCode(status int) string {
	switch status {
	case fiber.StatusNotFound:
		return CodeNotFound
	case fiber.StatusMethodNotAllowed:
		return CodeMethodNotAllowed
	case fiber.StatusRequestEntityTooLarge:
		return CodePayloadTooLarge
	case fiber.StatusBadRequest:
		return CodeBadRequest
	default:
		if status >= fiber.StatusInternalServerError {
			return CodeInternal
		}
		return CodeBadRequest
	}
}

// fiberErrorMessage keeps Fiber's own status texts (e.g. "Not Found") but
// replaces any 5xx text with a generic message.
func fiberErrorMessage(err *fiber.Error) string {
	if err.Code >= fiber.StatusInternalServerError {
		return "internal server error"
	}
	return err.Message
}
