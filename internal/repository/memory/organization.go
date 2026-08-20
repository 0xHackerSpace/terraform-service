package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// OrganizationRepository is a concurrency-safe in-memory store of
// organizations. It satisfies service.OrganizationRepository.
type OrganizationRepository struct {
	store *store[domain.Organization]
}

// NewOrganizationRepository returns an empty store. Name is the secondary
// unique key, compared case-insensitively so "Acme" and "acme" cannot coexist.
func NewOrganizationRepository() *OrganizationRepository {
	return &OrganizationRepository{
		store: newStore("organization",
			func(o domain.Organization) string { return o.ID },
			func(o domain.Organization) string { return strings.ToLower(o.Name) },
			nil,
		),
	}
}

func (r *OrganizationRepository) Create(ctx context.Context, org *domain.Organization) error {
	if org == nil {
		return fmt.Errorf("organization must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.create(ctx, *org)
}

func (r *OrganizationRepository) FindByID(ctx context.Context, id string) (*domain.Organization, error) {
	org, err := r.store.findByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &org, nil
}

// Exists reports whether the organization is present. Child use cases call it
// to refuse a reference to an organization that is not there.
func (r *OrganizationRepository) Exists(ctx context.Context, id string) (bool, error) {
	return r.store.exists(ctx, id)
}

func (r *OrganizationRepository) List(ctx context.Context) ([]domain.Organization, error) {
	return r.store.list(ctx, nil, byCreation(
		func(o domain.Organization) time.Time { return o.CreatedAt },
		func(o domain.Organization) string { return o.ID },
	))
}

func (r *OrganizationRepository) Delete(ctx context.Context, id string) error {
	return r.store.delete(ctx, id)
}
