package domain

import (
	"regexp"
	"strings"
	"time"
)

// emailPattern is a deliberately permissive check. Full RFC 5322 validation is
// not worth the complexity; delivery is the only real proof an address works.
var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s.]+\.[^@\s]+$`)

const (
	maxNameLength  = 128
	maxEmailLength = 254 // RFC 5321 limit for a forward-path.
)

// User is the core entity of the application.
type User struct {
	ID        string
	Name      string
	Email     string
	CreatedAt time.Time
}

// NewUser builds a valid User or reports why the input is unacceptable.
// Invariants: ID, Name and Email are non-empty; Email is normalised to
// lowercase; CreatedAt is always set.
func NewUser(id, name, email string, createdAt time.Time) (*User, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))

	if id == "" {
		return nil, newValidationError("id", "must not be empty")
	}
	if name == "" {
		return nil, newValidationError("name", "must not be empty")
	}
	if len(name) > maxNameLength {
		return nil, newValidationError("name", "must not exceed 128 characters")
	}
	if len(email) > maxEmailLength {
		return nil, newValidationError("email", "must not exceed 254 characters")
	}
	if !emailPattern.MatchString(email) {
		return nil, newValidationError("email", "must be a valid email address")
	}
	if createdAt.IsZero() {
		return nil, newValidationError("created_at", "must not be zero")
	}

	return &User{ID: id, Name: name, Email: email, CreatedAt: createdAt.UTC()}, nil
}
