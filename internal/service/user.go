package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// UserRepository is the persistence port for users. It is declared here, in the
// package that consumes it, so adapters depend on the application and not the
// other way around.
type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	FindByID(ctx context.Context, id string) (*domain.User, error)
	List(ctx context.Context) ([]domain.User, error)
	Delete(ctx context.Context, id string) error
}

// UserService implements the user use cases.
type UserService struct {
	repository UserRepository
	newID      IDGenerator
	now        Clock
}

// NewUserService wires a UserService. newID and now are optional: when nil,
// sensible production defaults are used.
func NewUserService(repository UserRepository, newID IDGenerator, now Clock) *UserService {
	newID, now = defaults(newID, now)
	return &UserService{repository: repository, newID: newID, now: now}
}

// CreateUserInput carries the data required to create a user. It is an
// application-level input, independent of any transport representation.
type CreateUserInput struct {
	Name  string
	Email string
}

// Create validates the input, builds the entity and persists it. It returns an
// error wrapping domain.ErrInvalidInput for bad input and
// domain.ErrAlreadyExists when the email is already taken.
func (s *UserService) Create(ctx context.Context, in CreateUserInput) (*domain.User, error) {
	user, err := domain.NewUser(s.newID(), in.Name, in.Email, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.repository.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

// Get returns the user with the given ID, or an error wrapping
// domain.ErrNotFound.
func (s *UserService) Get(ctx context.Context, id string) (*domain.User, error) {
	if strings.TrimSpace(id) == "" {
		return nil, &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	user, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get user %q: %w", id, err)
	}
	return user, nil
}

// List returns every user, ordered by creation time (oldest first).
func (s *UserService) List(ctx context.Context) ([]domain.User, error) {
	users, err := s.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

// Delete removes a user, returning an error wrapping domain.ErrNotFound when it
// does not exist.
func (s *UserService) Delete(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete user %q: %w", id, err)
	}
	return nil
}
