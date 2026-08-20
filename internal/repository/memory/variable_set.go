package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// VariableSetRepository is a concurrency-safe in-memory store of variable sets.
// It satisfies service.VariableSetRepository.
type VariableSetRepository struct {
	store *store[domain.VariableSet]
}

// NewVariableSetRepository returns an empty store. A set's name is unique
// within its organization.
//
// A variable set owns a slice, so it needs a real deep copy: a plain value copy
// would share the backing array with the caller.
func NewVariableSetRepository() *VariableSetRepository {
	return &VariableSetRepository{
		store: newStore("variable set",
			func(s domain.VariableSet) string { return s.ID },
			func(s domain.VariableSet) string {
				return s.OrganizationID + "/" + strings.ToLower(s.Name)
			},
			cloneVariableSet,
		),
	}
}

func cloneVariableSet(set domain.VariableSet) domain.VariableSet {
	set.Variables = append([]domain.Variable(nil), set.Variables...)
	return set
}

func (r *VariableSetRepository) Create(ctx context.Context, set *domain.VariableSet) error {
	if set == nil {
		return fmt.Errorf("variable set must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.create(ctx, *set)
}

func (r *VariableSetRepository) FindByID(ctx context.Context, id string) (*domain.VariableSet, error) {
	set, err := r.store.findByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &set, nil
}

func (r *VariableSetRepository) ListByOrganization(ctx context.Context, organizationID string) ([]domain.VariableSet, error) {
	return r.store.list(ctx,
		func(s domain.VariableSet) bool { return s.OrganizationID == organizationID },
		byCreation(
			func(s domain.VariableSet) time.Time { return s.CreatedAt },
			func(s domain.VariableSet) string { return s.ID },
		))
}

// CountByOrganization reports how many variable sets an organization holds.
func (r *VariableSetRepository) CountByOrganization(ctx context.Context, organizationID string) (int, error) {
	return r.store.count(ctx, func(s domain.VariableSet) bool { return s.OrganizationID == organizationID })
}

func (r *VariableSetRepository) Delete(ctx context.Context, id string) error {
	return r.store.delete(ctx, id)
}
