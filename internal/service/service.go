// Package service holds the application use cases. It orchestrates the domain
// and the ports it depends on, and knows nothing about HTTP or Fiber.
package service

import (
	"context"
	"fmt"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// IDGenerator produces unique identifiers for new entities. It is a port so
// tests can make identifiers deterministic.
type IDGenerator func() string

// Clock returns the current time. Injected for the same reason as IDGenerator.
type Clock func() time.Time

// ExistsFunc reports whether a parent entity is present. It is a function
// rather than an interface because it is a single behaviour: the composition
// root supplies it as a method value, and a test supplies a one-line closure.
type ExistsFunc func(ctx context.Context, id string) (bool, error)

// Dependents counts the children that block a parent's deletion. Nothing in the
// domain enforces referential integrity — that is the use case's job, and this
// is where it happens.
//
// The composition root supplies one per child collection:
//
//	service.Dependents{Label: "projects", Count: projectRepository.CountByOrganization}
type Dependents struct {
	// Label names the collection in the error message, so the caller learns
	// what is in the way.
	Label string
	Count func(ctx context.Context, parentID string) (int, error)
}

// defaults resolves the optional collaborators every service accepts, so each
// constructor does not repeat the same two nil checks.
func defaults(newID IDGenerator, now Clock) (IDGenerator, Clock) {
	if newID == nil {
		newID = defaultIDGenerator
	}
	if now == nil {
		now = time.Now
	}
	return newID, now
}

// requireParent confirms a parent exists before a child references it. A
// missing parent is reported as ErrNotFound: the parent is named in the request
// path, so the resource the caller addressed genuinely is not there.
func requireParent(ctx context.Context, exists ExistsFunc, parent, id string) error {
	if id == "" {
		return &domain.ValidationError{Field: parent + "_id", Message: "must not be empty"}
	}
	found, err := exists(ctx, id)
	if err != nil {
		return fmt.Errorf("check %s %q: %w", parent, id, err)
	}
	if !found {
		return fmt.Errorf("%s %q: %w", parent, id, domain.ErrNotFound)
	}
	return nil
}

// guardDependents refuses a deletion that would orphan children, reporting the
// first collection that is not empty.
func guardDependents(ctx context.Context, dependents []Dependents, entity, id string) error {
	for _, dependent := range dependents {
		count, err := dependent.Count(ctx, id)
		if err != nil {
			return fmt.Errorf("count %s of %s %q: %w", dependent.Label, entity, id, err)
		}
		if count > 0 {
			return fmt.Errorf("%s %q still has %d %s: %w",
				entity, id, count, dependent.Label, domain.ErrConflict)
		}
	}
	return nil
}
