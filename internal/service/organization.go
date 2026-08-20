package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// OrganizationRepository is the persistence port for organizations, declared
// here in the package that consumes it.
type OrganizationRepository interface {
	Create(ctx context.Context, org *domain.Organization) error
	FindByID(ctx context.Context, id string) (*domain.Organization, error)
	Exists(ctx context.Context, id string) (bool, error)
	List(ctx context.Context) ([]domain.Organization, error)
	Delete(ctx context.Context, id string) error
}

// OrganizationService implements the organization use cases.
type OrganizationService struct {
	repository OrganizationRepository
	dependents []Dependents
	newID      IDGenerator
	now        Clock
}

// NewOrganizationService wires an OrganizationService. dependents are the child
// collections that block deletion; newID and now default to UUIDv4 and
// time.Now when nil.
func NewOrganizationService(
	repository OrganizationRepository,
	dependents []Dependents,
	newID IDGenerator,
	now Clock,
) *OrganizationService {
	newID, now = defaults(newID, now)
	return &OrganizationService{repository: repository, dependents: dependents, newID: newID, now: now}
}

// CreateOrganizationInput carries the data required to create an organization.
type CreateOrganizationInput struct {
	Name  string
	Email string
}

// Create validates the input, builds the entity and persists it.
func (s *OrganizationService) Create(ctx context.Context, in CreateOrganizationInput) (*domain.Organization, error) {
	org, err := domain.NewOrganization(s.newID(), in.Name, in.Email, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.repository.Create(ctx, org); err != nil {
		return nil, fmt.Errorf("create organization: %w", err)
	}
	return org, nil
}

// Get returns the organization with the given ID.
func (s *OrganizationService) Get(ctx context.Context, id string) (*domain.Organization, error) {
	if strings.TrimSpace(id) == "" {
		return nil, &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	org, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get organization %q: %w", id, err)
	}
	return org, nil
}

// List returns every organization, oldest first.
func (s *OrganizationService) List(ctx context.Context) ([]domain.Organization, error) {
	orgs, err := s.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list organizations: %w", err)
	}
	return orgs, nil
}

// Delete removes an organization. It refuses while the organization still holds
// projects, variable sets or modules, so nothing is orphaned.
func (s *OrganizationService) Delete(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	if _, err := s.repository.FindByID(ctx, id); err != nil {
		return fmt.Errorf("delete organization %q: %w", id, err)
	}
	if err := guardDependents(ctx, s.dependents, "organization", id); err != nil {
		return err
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete organization %q: %w", id, err)
	}
	return nil
}

// Exists reports whether an organization is present. It is the ExistsFunc the
// child services consume.
func (s *OrganizationService) Exists(ctx context.Context, id string) (bool, error) {
	return s.repository.Exists(ctx, id)
}
