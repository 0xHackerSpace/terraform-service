package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// WorkspaceRepository is the persistence port for workspaces.
type WorkspaceRepository interface {
	Create(ctx context.Context, workspace *domain.Workspace) error
	FindByID(ctx context.Context, id string) (*domain.Workspace, error)
	ListByProject(ctx context.Context, projectID string) ([]domain.Workspace, error)
	Delete(ctx context.Context, id string) error
}

// ProjectFinder resolves the parent project of a workspace. A workspace derives
// its organization from its project rather than being told, so the two can
// never disagree.
type ProjectFinder func(ctx context.Context, id string) (*domain.Project, error)

// WorkspaceService implements the workspace use cases.
type WorkspaceService struct {
	repository  WorkspaceRepository
	findProject ProjectFinder
	dependents  []Dependents
	newID       IDGenerator
	now         Clock
}

// NewWorkspaceService wires a WorkspaceService.
func NewWorkspaceService(
	repository WorkspaceRepository,
	findProject ProjectFinder,
	dependents []Dependents,
	newID IDGenerator,
	now Clock,
) *WorkspaceService {
	newID, now = defaults(newID, now)
	return &WorkspaceService{
		repository:  repository,
		findProject: findProject,
		dependents:  dependents,
		newID:       newID,
		now:         now,
	}
}

// CreateWorkspaceInput carries the data required to create a workspace.
//
// There is no OrganizationID: it is taken from the project, so a caller cannot
// place a workspace in one organization's project while claiming another.
type CreateWorkspaceInput struct {
	ProjectID        string
	Name             string
	Description      string
	TerraformVersion string
	ExecutionMode    string
	AutoApply        bool
	WorkingDirectory string
}

// Create resolves the project, inherits its organization, then builds and
// persists the workspace.
func (s *WorkspaceService) Create(ctx context.Context, in CreateWorkspaceInput) (*domain.Workspace, error) {
	project, err := s.requireProject(ctx, in.ProjectID)
	if err != nil {
		return nil, err
	}

	workspace, err := domain.NewWorkspace(domain.WorkspaceParams{
		ID:               s.newID(),
		OrganizationID:   project.OrganizationID,
		ProjectID:        project.ID,
		Name:             in.Name,
		Description:      in.Description,
		TerraformVersion: in.TerraformVersion,
		ExecutionMode:    domain.ExecutionMode(in.ExecutionMode),
		AutoApply:        in.AutoApply,
		WorkingDirectory: in.WorkingDirectory,
		CreatedAt:        s.now(),
	})
	if err != nil {
		return nil, err
	}
	if err := s.repository.Create(ctx, workspace); err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	return workspace, nil
}

// Get returns the workspace with the given ID.
func (s *WorkspaceService) Get(ctx context.Context, id string) (*domain.Workspace, error) {
	if strings.TrimSpace(id) == "" {
		return nil, &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	workspace, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get workspace %q: %w", id, err)
	}
	return workspace, nil
}

// ListByProject returns a project's workspaces, oldest first.
func (s *WorkspaceService) ListByProject(ctx context.Context, projectID string) ([]domain.Workspace, error) {
	if _, err := s.requireProject(ctx, projectID); err != nil {
		return nil, err
	}
	workspaces, err := s.repository.ListByProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("list workspaces of project %q: %w", projectID, err)
	}
	return workspaces, nil
}

// Delete removes a workspace, refusing while it still has runs: a run is the
// audit trail of a change to real infrastructure.
func (s *WorkspaceService) Delete(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return &domain.ValidationError{Field: "id", Message: "must not be empty"}
	}
	if _, err := s.repository.FindByID(ctx, id); err != nil {
		return fmt.Errorf("delete workspace %q: %w", id, err)
	}
	if err := guardDependents(ctx, s.dependents, "workspace", id); err != nil {
		return err
	}
	if err := s.repository.Delete(ctx, id); err != nil {
		return fmt.Errorf("delete workspace %q: %w", id, err)
	}
	return nil
}

func (s *WorkspaceService) requireProject(ctx context.Context, projectID string) (*domain.Project, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, &domain.ValidationError{Field: "project_id", Message: "must not be empty"}
	}
	project, err := s.findProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("project %q: %w", projectID, err)
	}
	return project, nil
}
