package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// ProjectRepository is the persistence port for projects.
type ProjectRepository interface {
	Create(ctx context.Context, project *domain.Project) error
	FindByID(ctx context.Context, id string) (*domain.Project, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.Project, error)
	Delete(ctx context.Context, id string) error
}

// ProjectService implements the project use cases.
type ProjectService struct {
	repository         ProjectRepository
	organizationExists ExistsFunc
	dependents         []Dependents
	newID              IDGenerator
	now                Clock
}

// NewProjectService wires a ProjectService. organizationExists is consulted
// before a project is created, because the domain deliberately does not enforce
// referential integrity.
func NewProjectService(
	repository ProjectRepository,
	organizationExists ExistsFunc,
	dependents []Dependents,
	newID IDGenerator,
	now Clock,
) *ProjectService {
	newID, now = defaults(newID, now)
	return &ProjectService{
		repository:         repository,
		organizationExists: organizationExists,
		dependents:         dependents,
		newID:              newID,
		now:                now,
	}
}

// CreateProjectInput carries the data required to create a project.
type CreateProjectInput struct {
	OrganizationID string
	Name           string
	Description    string
}

// Create verifies the organization exists, then builds and persists the
// project.
func (s *ProjectService) Create(ctx context.Context, in CreateProjectInput) (*domain.Project, error) {
	if err := requireParent(ctx, s.organizationExists, "organization", in.OrganizationID); err != nil {
		return nil, err
	}

	project, err := domain.NewProject(s.newID(), in.OrganizationID, in.Name, in.Description, s.now())
	if err != nil {
		return nil, err
	}
	if err := s.repository.Create(ctx, project); err != nil {
		return nil, fmt.Errorf("create project: %w", err)
	}
	return project, nil
}

// Get returns the project with the given ID.
func (s *ProjectService) Get(ctx context.Context, id string) (*domain.Project, error) {
	if strings.TrimSpace(id) == "" {
		return nil, &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	project, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get project %q: %w", id, err)
	}
	return project, nil
}

// ListByOrganization returns an organization's projects, oldest first. It
// reports ErrNotFound when the organization itself does not exist, so an empty
// list always means "none yet" rather than "wrong organization".
func (s *ProjectService) ListByOrganization(ctx context.Context, organizationID string) ([]domain.Project, error) {
	if err := requireParent(ctx, s.organizationExists, "organization", organizationID); err != nil {
		return nil, err
	}
	projects, err := s.repository.ListByOrganization(ctx, organizationID)
	if err != nil {
		return nil, fmt.Errorf("list projects of organization %q: %w", organizationID, err)
	}
	return projects, nil
}

// Delete removes a project, refusing while it still holds workspaces.
func (s *ProjectService) Delete(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	if _, err := s.repository.FindByID(ctx, id); err != nil {
		return fmt.Errorf("delete project %q: %w", id, err)
	}
	if err := guardDependents(ctx, s.dependents, "project", id); err != nil {
		return err
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete project %q: %w", id, err)
	}
	return nil
}
