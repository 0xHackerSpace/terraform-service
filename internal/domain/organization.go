package domain

import (
	"strings"
	"time"
)

// Organization is the top-level tenant. Every project, variable set and module
// belongs to exactly one organization, and it is the boundary across which
// nothing is shared implicitly.
type Organization struct {
	ID    string
	Name  string
	Email string
	// CreatedAt is the instant the organization was registered, in UTC.
	CreatedAt time.Time
}

// NewOrganization builds a valid Organization or reports why the input is
// unacceptable.
//
// Invariants: ID is well-formed; Name is an addressable identifier, since it
// appears in API paths; Email is a valid owner contact, normalised to
// lowercase; CreatedAt is set.
//
// Name uniqueness is not checked here: it is a property of the collection, so
// the repository enforces it — see the note on User email in the domain model.
func NewOrganization(id, name, email string, createdAt time.Time) (*Organization, error) {
	id, err := validateID("id", id)
	if err != nil {
		return nil, err
	}
	name, err = validateIdentifier("name", name)
	if err != nil {
		return nil, err
	}

	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > maxEmailLength {
		return nil, newValidationError("email", "must not exceed 254 characters")
	}
	if !emailPattern.MatchString(email) {
		return nil, newValidationError("email", "must be a valid email address")
	}

	if createdAt.IsZero() {
		return nil, newValidationError("created_at", "must not be zero")
	}

	return &Organization{ID: id, Name: name, Email: email, CreatedAt: createdAt.UTC()}, nil
}
