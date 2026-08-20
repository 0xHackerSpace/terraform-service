package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// VariableSetRepository is the persistence port for variable sets.
type VariableSetRepository interface {
	Create(ctx context.Context, set *domain.VariableSet) error
	FindByID(ctx context.Context, id string) (*domain.VariableSet, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.VariableSet, error)
	Delete(ctx context.Context, id string) error
}

// VariableSetService implements the variable set use cases.
type VariableSetService struct {
	repository         VariableSetRepository
	organizationExists ExistsFunc
	newID              IDGenerator
	now                Clock
}

// NewVariableSetService wires a VariableSetService.
func NewVariableSetService(
	repository VariableSetRepository,
	organizationExists ExistsFunc,
	newID IDGenerator,
	now Clock,
) *VariableSetService {
	newID, now = defaults(newID, now)
	return &VariableSetService{
		repository:         repository,
		organizationExists: organizationExists,
		newID:              newID,
		now:                now,
	}
}

// VariableInput is one variable of a set, as the application receives it.
type VariableInput struct {
	Key       string
	Value     string
	Category  string
	Sensitive bool
	HCL       bool
}

// CreateVariableSetInput carries the data required to create a variable set.
type CreateVariableSetInput struct {
	OrganizationID string
	Name           string
	Description    string
	Global         bool
	Variables      []VariableInput
}

// Create verifies the organization exists, builds every variable through the
// domain constructor, then persists the set.
func (s *VariableSetService) Create(ctx context.Context, in CreateVariableSetInput) (*domain.VariableSet, error) {
	if err := requireParent(ctx, s.organizationExists, "organization", in.OrganizationID); err != nil {
		return nil, err
	}

	variables := make([]domain.Variable, 0, len(in.Variables))
	for _, variable := range in.Variables {
		built, err := domain.NewVariable(
			variable.Key, variable.Value,
			domain.VariableCategory(variable.Category),
			variable.Sensitive, variable.HCL,
		)
		if err != nil {
			return nil, err
		}
		variables = append(variables, built)
	}

	set, err := domain.NewVariableSet(domain.VariableSetParams{
		ID:             s.newID(),
		OrganizationID: in.OrganizationID,
		Name:           in.Name,
		Description:    in.Description,
		Global:         in.Global,
		Variables:      variables,
		CreatedAt:      s.now(),
	})
	if err != nil {
		return nil, err
	}
	if err := s.repository.Create(ctx, set); err != nil {
		return nil, fmt.Errorf("create variable set: %w", err)
	}
	return set, nil
}

// Get returns the variable set with the given ID.
func (s *VariableSetService) Get(ctx context.Context, id string) (*domain.VariableSet, error) {
	if strings.TrimSpace(id) == "" {
		return nil, &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	set, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get variable set %q: %w", id, err)
	}
	return set, nil
}

// ListByOrganization returns an organization's variable sets, oldest first.
func (s *VariableSetService) ListByOrganization(ctx context.Context, organizationID string) ([]domain.VariableSet, error) {
	if err := requireParent(ctx, s.organizationExists, "organization", organizationID); err != nil {
		return nil, err
	}
	sets, err := s.repository.ListByOrganization(ctx, organizationID)
	if err != nil {
		return nil, fmt.Errorf("list variable sets of organization %q: %w", organizationID, err)
	}
	return sets, nil
}

// Delete removes a variable set. Nothing depends on a set, so there is no guard.
func (s *VariableSetService) Delete(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete variable set %q: %w", id, err)
	}
	return nil
}
