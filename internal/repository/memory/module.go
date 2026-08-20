package memory

import (
	"context"
	"fmt"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// ModuleRepository is a concurrency-safe in-memory store of registry modules.
// It satisfies service.ModuleRepository.
type ModuleRepository struct {
	store *store[domain.Module]
}

// NewModuleRepository returns an empty store. A module's identity in the
// registry is namespace/name/provider, unique within its organization.
//
// A module owns its version slice, so it needs a real deep copy.
func NewModuleRepository() *ModuleRepository {
	return &ModuleRepository{
		store: newStore("module",
			func(m domain.Module) string { return m.ID },
			func(m domain.Module) string { return m.OrganizationID + "/" + m.Source() },
			cloneModule,
		),
	}
}

func cloneModule(module domain.Module) domain.Module {
	module.Versions = append([]string(nil), module.Versions...)
	return module
}

func (r *ModuleRepository) Create(ctx context.Context, module *domain.Module) error {
	if module == nil {
		return fmt.Errorf("module must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.create(ctx, *module)
}

func (r *ModuleRepository) FindByID(ctx context.Context, id string) (*domain.Module, error) {
	module, err := r.store.findByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &module, nil
}

// Update persists a module whose version list has changed.
func (r *ModuleRepository) Update(ctx context.Context, module *domain.Module) error {
	if module == nil {
		return fmt.Errorf("module must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.update(ctx, *module)
}

func (r *ModuleRepository) ListByOrganization(ctx context.Context, organizationID string) ([]domain.Module, error) {
	return r.store.list(ctx,
		func(m domain.Module) bool { return m.OrganizationID == organizationID },
		byCreation(
			func(m domain.Module) time.Time { return m.CreatedAt },
			func(m domain.Module) string { return m.ID },
		))
}

// CountByOrganization reports how many modules an organization holds.
func (r *ModuleRepository) CountByOrganization(ctx context.Context, organizationID string) (int, error) {
	return r.store.count(ctx, func(m domain.Module) bool { return m.OrganizationID == organizationID })
}

func (r *ModuleRepository) Delete(ctx context.Context, id string) error {
	return r.store.delete(ctx, id)
}
