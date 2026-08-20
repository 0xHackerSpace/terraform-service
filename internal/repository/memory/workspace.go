package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// WorkspaceRepository is a concurrency-safe in-memory store of workspaces. It
// satisfies service.WorkspaceRepository.
type WorkspaceRepository struct {
	store *store[domain.Workspace]
}

// NewWorkspaceRepository returns an empty store. A workspace name is unique
// within its organization — not merely within its project — which is why the
// entity carries the organization ID.
func NewWorkspaceRepository() *WorkspaceRepository {
	return &WorkspaceRepository{
		store: newStore("workspace",
			func(w domain.Workspace) string { return w.ID },
			func(w domain.Workspace) string {
				return w.OrganizationID + "/" + strings.ToLower(w.Name)
			},
			nil,
		),
	}
}

func (r *WorkspaceRepository) Create(ctx context.Context, workspace *domain.Workspace) error {
	if workspace == nil {
		return fmt.Errorf("workspace must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.create(ctx, *workspace)
}

func (r *WorkspaceRepository) FindByID(ctx context.Context, id string) (*domain.Workspace, error) {
	workspace, err := r.store.findByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &workspace, nil
}

func (r *WorkspaceRepository) ListByProject(ctx context.Context, projectID string) ([]domain.Workspace, error) {
	return r.store.list(ctx,
		func(w domain.Workspace) bool { return w.ProjectID == projectID },
		byCreation(
			func(w domain.Workspace) time.Time { return w.CreatedAt },
			func(w domain.Workspace) string { return w.ID },
		))
}

// CountByProject reports how many workspaces a project still holds.
func (r *WorkspaceRepository) CountByProject(ctx context.Context, projectID string) (int, error) {
	return r.store.count(ctx, func(w domain.Workspace) bool { return w.ProjectID == projectID })
}

func (r *WorkspaceRepository) Delete(ctx context.Context, id string) error {
	return r.store.delete(ctx, id)
}
