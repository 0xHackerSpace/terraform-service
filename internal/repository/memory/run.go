package memory

import (
	"context"
	"fmt"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// RunRepository is a concurrency-safe in-memory store of runs. It satisfies
// service.RunRepository.
type RunRepository struct {
	store *store[domain.Run]
}

// NewRunRepository returns an empty store. A run has no secondary unique key:
// a workspace may have any number of runs.
func NewRunRepository() *RunRepository {
	return &RunRepository{
		store: newStore("run",
			func(r domain.Run) string { return r.ID },
			nil,
			nil,
		),
	}
}

func (r *RunRepository) Create(ctx context.Context, run *domain.Run) error {
	if run == nil {
		return fmt.Errorf("run must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.create(ctx, *run)
}

func (r *RunRepository) FindByID(ctx context.Context, id string) (*domain.Run, error) {
	run, err := r.store.findByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// Update persists a run whose status has advanced.
func (r *RunRepository) Update(ctx context.Context, run *domain.Run) error {
	if run == nil {
		return fmt.Errorf("run must not be nil: %w", domain.ErrInvalidInput)
	}
	return r.store.update(ctx, *run)
}

// ListByWorkspace returns a workspace's runs, newest last.
func (r *RunRepository) ListByWorkspace(ctx context.Context, workspaceID string) ([]domain.Run, error) {
	return r.store.list(ctx,
		func(run domain.Run) bool { return run.WorkspaceID == workspaceID },
		byCreation(
			func(run domain.Run) time.Time { return run.CreatedAt },
			func(run domain.Run) string { return run.ID },
		))
}

// CountByWorkspace reports how many runs a workspace still holds.
func (r *RunRepository) CountByWorkspace(ctx context.Context, workspaceID string) (int, error) {
	return r.store.count(ctx, func(run domain.Run) bool { return run.WorkspaceID == workspaceID })
}
