package handler

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/service"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// WorkspaceUseCases is the transport's view of the workspace use cases.
type WorkspaceUseCases interface {
	Create(ctx context.Context, in service.CreateWorkspaceInput) (*domain.Workspace, error)
	Get(ctx context.Context, id string) (*domain.Workspace, error)
	ListByProject(ctx context.Context, projectID string) ([]domain.Workspace, error)
	Delete(ctx context.Context, id string) error
}

// WorkspaceHandler exposes the workspace resource over HTTP.
type WorkspaceHandler struct {
	workspaces WorkspaceUseCases
}

// NewWorkspaceHandler wires a WorkspaceHandler.
func NewWorkspaceHandler(workspaces WorkspaceUseCases) *WorkspaceHandler {
	return &WorkspaceHandler{workspaces: workspaces}
}

// CreateWorkspaceRequest is the accepted body of
// POST /api/v1/projects/:project_id/workspaces.
//
// There is no organization_id: the workspace inherits it from the project named
// in the path.
type CreateWorkspaceRequest struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	TerraformVersion string `json:"terraform_version"`
	ExecutionMode    string `json:"execution_mode"`
	AutoApply        bool   `json:"auto_apply"`
	WorkingDirectory string `json:"working_directory"`
}

// WorkspaceResponse is the wire representation of a workspace.
type WorkspaceResponse struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organization_id"`
	ProjectID        string    `json:"project_id"`
	Name             string    `json:"name"`
	Description      string    `json:"description,omitempty"`
	TerraformVersion string    `json:"terraform_version"`
	ExecutionMode    string    `json:"execution_mode"`
	AutoApply        bool      `json:"auto_apply"`
	WorkingDirectory string    `json:"working_directory,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

// ListWorkspacesResponse wraps the collection.
type ListWorkspacesResponse struct {
	Workspaces []WorkspaceResponse `json:"workspaces"`
}

func toWorkspaceResponse(workspace domain.Workspace) WorkspaceResponse {
	return WorkspaceResponse{
		ID:               workspace.ID,
		OrganizationID:   workspace.OrganizationID,
		ProjectID:        workspace.ProjectID,
		Name:             workspace.Name,
		Description:      workspace.Description,
		TerraformVersion: workspace.TerraformVersion,
		ExecutionMode:    workspace.ExecutionMode.String(),
		AutoApply:        workspace.AutoApply,
		WorkingDirectory: workspace.WorkingDirectory,
		CreatedAt:        workspace.CreatedAt,
	}
}

// Create handles POST /api/v1/projects/:project_id/workspaces.
func (h *WorkspaceHandler) Create(c *fiber.Ctx) error {
	var req CreateWorkspaceRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	workspace, err := h.workspaces.Create(c.UserContext(), service.CreateWorkspaceInput{
		ProjectID:        c.Params(paramProjectID),
		Name:             req.Name,
		Description:      req.Description,
		TerraformVersion: req.TerraformVersion,
		ExecutionMode:    req.ExecutionMode,
		AutoApply:        req.AutoApply,
		WorkingDirectory: req.WorkingDirectory,
	})
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toWorkspaceResponse(*workspace))
}

// Get handles GET /api/v1/workspaces/:workspace_id.
func (h *WorkspaceHandler) Get(c *fiber.Ctx) error {
	workspace, err := h.workspaces.Get(c.UserContext(), c.Params(paramWorkspaceID))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toWorkspaceResponse(*workspace))
}

// ListByProject handles GET /api/v1/projects/:project_id/workspaces.
func (h *WorkspaceHandler) ListByProject(c *fiber.Ctx) error {
	workspaces, err := h.workspaces.ListByProject(c.UserContext(), c.Params(paramProjectID))
	if err != nil {
		return err
	}

	body := ListWorkspacesResponse{Workspaces: make([]WorkspaceResponse, 0, len(workspaces))}
	for _, workspace := range workspaces {
		body.Workspaces = append(body.Workspaces, toWorkspaceResponse(workspace))
	}
	return response.JSON(c, fiber.StatusOK, body)
}

// Delete handles DELETE /api/v1/workspaces/:workspace_id.
func (h *WorkspaceHandler) Delete(c *fiber.Ctx) error {
	if err := h.workspaces.Delete(c.UserContext(), c.Params(paramWorkspaceID)); err != nil {
		return err
	}
	return response.NoContent(c)
}
