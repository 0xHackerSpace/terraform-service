// Package memory provides in-memory implementations of the repository ports.
// It keeps the project free of a database while still exercising the
// architectural boundary; a SQL adapter can replace it without touching the
// services or the domain.
package memory

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// UserRepository is a concurrency-safe in-memory store of users. It satisfies
// service.UserRepository; the interface is intentionally not restated here.
type UserRepository struct {
	store *store[domain.User]
}

// NewUserRepository returns an empty store ready for use. Email is the
// secondary unique key, compared case-insensitively.
func NewUserRepository() *UserRepository {
	return &UserRepository{
		store: newStore("user",
			func(u domain.User) string { return u.ID },
			func(u domain.User) string { return strings.ToLower(u.Email) },
			nil, // domain.User holds no reference types.
		),
	}
}

// Create stores the user. It returns an error wrapping domain.ErrAlreadyExists
// when the ID or the email is already taken.
func (r *UserRepository) Create(ctx context.Context, user *domain.User) error {
	if user == nil {
		return fmt.Errorf("user must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.create(ctx, *user)
}

// FindByID returns a copy of the stored user, or an error wrapping
// domain.ErrNotFound.
func (r *UserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	user, err := r.store.findByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// List returns every user ordered by CreatedAt, then by ID so the order is
// stable for users created within the same clock tick.
func (r *UserRepository) List(ctx context.Context) ([]domain.User, error) {
	return r.store.list(ctx, nil, func(a, b domain.User) bool {
		if a.CreatedAt.Equal(b.CreatedAt) {
			return a.ID < b.ID
		}
		return a.CreatedAt.Before(b.CreatedAt)
	})
}

// Delete removes a user, or returns an error wrapping domain.ErrNotFound.
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	return r.store.delete(ctx, id)
}
