package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// RunRepository is the persistence port for runs. Runs are never deleted: they
// are the record of what was done to real infrastructure.
type RunRepository interface {
	Create(ctx context.Context, run *domain.Run) error
	FindByID(ctx context.Context, id string) (*domain.Run, error)
	Update(ctx context.Context, run *domain.Run) error
	ListByWorkspace(ctx context.Context, workspaceID string) ([]domain.Run, error)
}

// WorkspaceFinder resolves the workspace a run belongs to.
type WorkspaceFinder func(ctx context.Context, id string) (*domain.Workspace, error)

// RunService implements the run use cases.
type RunService struct {
	repository    RunRepository
	findWorkspace WorkspaceFinder
	newID         IDGenerator
	now           Clock
}

// NewRunService wires a RunService.
func NewRunService(
	repository RunRepository,
	findWorkspace WorkspaceFinder,
	newID IDGenerator,
	now Clock,
) *RunService {
	newID, now = defaults(newID, now)
	return &RunService{repository: repository, findWorkspace: findWorkspace, newID: newID, now: now}
}

// CreateRunInput carries the data required to queue a run.
//
// AutoApply is not a parameter: it is read from the workspace at creation, so
// changing the workspace later cannot retroactively alter a queued run.
type CreateRunInput struct {
	WorkspaceID string
	Message     string
	IsDestroy   bool
	CreatedBy   string
}

// Create resolves the workspace, inherits its auto-apply setting, then queues a
// pending run.
func (s *RunService) Create(ctx context.Context, in CreateRunInput) (*domain.Run, error) {
	workspace, err := s.requireWorkspace(ctx, in.WorkspaceID)
	if err != nil {
		return nil, err
	}

	run, err := domain.NewRun(domain.RunParams{
		ID:          s.newID(),
		WorkspaceID: workspace.ID,
		Message:     in.Message,
		IsDestroy:   in.IsDestroy,
		AutoApply:   workspace.AutoApply,
		CreatedBy:   in.CreatedBy,
		CreatedAt:   s.now(),
	})
	if err != nil {
		return nil, err
	}
	if err := s.repository.Create(ctx, run); err != nil {
		return nil, fmt.Errorf("create run: %w", err)
	}
	return run, nil
}

// Get returns the run with the given ID.
func (s *RunService) Get(ctx context.Context, id string) (*domain.Run, error) {
	if strings.TrimSpace(id) == "" {
		return nil, &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	run, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get run %q: %w", id, err)
	}
	return run, nil
}

// ListByWorkspace returns a workspace's runs, oldest first.
func (s *RunService) ListByWorkspace(ctx context.Context, workspaceID string) ([]domain.Run, error) {
	if _, err := s.requireWorkspace(ctx, workspaceID); err != nil {
		return nil, err
	}
	runs, err := s.repository.ListByWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list runs of workspace %q: %w", workspaceID, err)
	}
	return runs, nil
}

// Transition advances a run's status. The lifecycle itself lives in the domain;
// this use case only loads, applies and persists it.
func (s *RunService) Transition(ctx context.Context, id string, next domain.RunStatus) (*domain.Run, error) {
	run, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := run.TransitionTo(next, s.now()); err != nil {
		return nil, err
	}
	if err := s.repository.Update(ctx, run); err != nil {
		return nil, fmt.Errorf("update run %q: %w", id, err)
	}
	return run, nil
}

func (s *RunService) requireWorkspace(ctx context.Context, workspaceID string) (*domain.Workspace, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, &domain.ValidationError{Field: "workspace_id", Message: "must not be empty"}
	}
	workspace, err := s.findWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("workspace %q: %w", workspaceID, err)
	}
	return workspace, nil
}
