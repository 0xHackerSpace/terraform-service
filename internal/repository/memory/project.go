package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// ProjectRepository is a concurrency-safe in-memory store of projects. It
// satisfies service.ProjectRepository.
type ProjectRepository struct {
	store *store[domain.Project]
}

// NewProjectRepository returns an empty store. A project name is unique within
// its organization, so the unique key is scoped by organization rather than
// global.
func NewProjectRepository() *ProjectRepository {
	return &ProjectRepository{
		store: newStore("project",
			func(p domain.Project) string { return p.ID },
			func(p domain.Project) string {
				return p.OrganizationID + "/" + strings.ToLower(p.Name)
			},
			nil,
		),
	}
}

func (r *ProjectRepository) Create(ctx context.Context, project *domain.Project) error {
	if project == nil {
		return fmt.Errorf("project must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.create(ctx, *project)
}

func (r *ProjectRepository) FindByID(ctx context.Context, id string) (*domain.Project, error) {
	project, err := r.store.findByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &project, nil
}

func (r *ProjectRepository) ListByOrganization(ctx context.Context, organizationID string) ([]domain.Project, error) {
	return r.store.list(ctx,
		func(p domain.Project) bool { return p.OrganizationID == organizationID },
		byCreation(
			func(p domain.Project) time.Time { return p.CreatedAt },
			func(p domain.Project) string { return p.ID },
		))
}

// CountByOrganization reports how many projects an organization still holds,
// so the organization use case can refuse to orphan them.
func (r *ProjectRepository) CountByOrganization(ctx context.Context, organizationID string) (int, error) {
	return r.store.count(ctx, func(p domain.Project) bool { return p.OrganizationID == organizationID })
}

func (r *ProjectRepository) Delete(ctx context.Context, id string) error {
	return r.store.delete(ctx, id)
}
