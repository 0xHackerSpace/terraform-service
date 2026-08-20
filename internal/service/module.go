package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// ModuleRepository is the persistence port for registry modules.
type ModuleRepository interface {
	Create(ctx context.Context, module *domain.Module) error
	FindByID(ctx context.Context, id string) (*domain.Module, error)
	Update(ctx context.Context, module *domain.Module) error
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.Module, error)
	Delete(ctx context.Context, id string) error
}

// ModuleService implements the registry module use cases.
type ModuleService struct {
	repository         ModuleRepository
	organizationExists ExistsFunc
	newID              IDGenerator
	now                Clock
}

// NewModuleService wires a ModuleService.
func NewModuleService(
	repository ModuleRepository,
	organizationExists ExistsFunc,
	newID IDGenerator,
	now Clock,
) *ModuleService {
	newID, now = defaults(newID, now)
	return &ModuleService{
		repository:         repository,
		organizationExists: organizationExists,
		newID:              newID,
		now:                now,
	}
}

// CreateModuleInput carries the data required to register a module.
type CreateModuleInput struct {
	OrganizationID string
	Namespace      string
	Name           string
	Provider       string
	Description    string
	Versions       []string
}

// Create verifies the organization exists, then registers the module.
func (s *ModuleService) Create(ctx context.Context, in CreateModuleInput) (*domain.Module, error) {
	if err := requireParent(ctx, s.organizationExists, "organization", in.OrganizationID); err != nil {
		return nil, err
	}

	module, err := domain.NewModule(domain.ModuleParams{
		ID:             s.newID(),
		OrganizationID: in.OrganizationID,
		Namespace:      in.Namespace,
		Name:           in.Name,
		Provider:       in.Provider,
		Description:    in.Description,
		Versions:       in.Versions,
		CreatedAt:      s.now(),
	})
	if err != nil {
		return nil, err
	}
	if err := s.repository.Create(ctx, module); err != nil {
		return nil, fmt.Errorf("create module: %w", err)
	}
	return module, nil
}

// Get returns the module with the given ID.
func (s *ModuleService) Get(ctx context.Context, id string) (*domain.Module, error) {
	if strings.TrimSpace(id) == "" {
		return nil, &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	module, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get module %q: %w", id, err)
	}
	return module, nil
}

// ListByOrganization returns an organization's modules, oldest first.
func (s *ModuleService) ListByOrganization(ctx context.Context, organizationID string) ([]domain.Module, error) {
	if err := requireParent(ctx, s.organizationExists, "organization", organizationID); err != nil {
		return nil, err
	}
	modules, err := s.repository.ListByOrganization(ctx, organizationID)
	if err != nil {
		return nil, fmt.Errorf("list modules of organization %q: %w", organizationID, err)
	}
	return modules, nil
}

// PublishVersion adds a release to a module. Validation, uniqueness and
// ordering are the entity's rules; this use case loads, applies and persists.
func (s *ModuleService) PublishVersion(ctx context.Context, id, version string) (*domain.Module, error) {
	module, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := module.AddVersion(version); err != nil {
		return nil, err
	}
	if err := s.repository.Update(ctx, module); err != nil {
		return nil, fmt.Errorf("update module %q: %w", id, err)
	}
	return module, nil
}

// Delete removes a module from the registry.
func (s *ModuleService) Delete(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete module %q: %w", id, err)
	}
	return nil
}
