// Package memory provides an in-memory implementation of the repository ports.
// It keeps the bootstrap free of a database while still exercising the
// architectural boundary; a SQL adapter can replace it without touching the
// service or the domain.
package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// UserRepository is a concurrency-safe in-memory store of users. It satisfies
// service.UserRepository; the interface is intentionally not restated here.
type UserRepository struct {
	mu     sync.RWMutex
	users  map[string]domain.User
	emails map[string]string // lowercase email -> user ID
}

// NewUserRepository returns an empty store ready for use.
func NewUserRepository() *UserRepository {
	return &UserRepository{
		users:  make(map[string]domain.User),
		emails: make(map[string]string),
	}
}

// Create stores the user. It returns domain.ErrAlreadyExists when the ID or the
// email is already taken.
func (r *UserRepository) Create(ctx context.Context, user *domain.User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("user must not be nil: %w", domain.ErrInvalidInput)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.users[user.ID]; exists {
		return fmt.Errorf("user id %q: %w", user.ID, domain.ErrAlreadyExists)
	}
	email := strings.ToLower(user.Email)
	if _, exists := r.emails[email]; exists {
		return fmt.Errorf("user email %q: %w", user.Email, domain.ErrAlreadyExists)
	}

	r.users[user.ID] = *user
	r.emails[email] = user.ID
	return nil
}

// FindByID returns a copy of the stored user, or domain.ErrNotFound.
func (r *UserRepository) FindByID(ctx context.Context, id string) (*domain.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	user, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &user, nil
}

// List returns every user ordered by CreatedAt, then by ID so that the order is
// stable for users created within the same clock tick.
func (r *UserRepository) List(ctx context.Context) ([]domain.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	users := make([]domain.User, 0, len(r.users))
	for _, user := range r.users {
		users = append(users, user)
	}
	r.mu.RUnlock()

	sort.Slice(users, func(i, j int) bool {
		if users[i].CreatedAt.Equal(users[j].CreatedAt) {
			return users[i].ID < users[j].ID
		}
		return users[i].CreatedAt.Before(users[j].CreatedAt)
	})
	return users, nil
}

// Delete removes a user, or returns domain.ErrNotFound.
func (r *UserRepository) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	user, ok := r.users[id]
	if !ok {
		return domain.ErrNotFound
	}
	delete(r.users, id)
	delete(r.emails, strings.ToLower(user.Email))
	return nil
}
