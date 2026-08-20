package handler

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/service"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// ProjectUseCases is the transport's view of the project use cases.
type ProjectUseCases interface {
	Create(ctx context.Context, in service.CreateProjectInput) (*domain.Project, error)
	Get(ctx context.Context, id string) (*domain.Project, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.Project, error)
	Delete(ctx context.Context, id string) error
}

// ProjectHandler exposes the project resource over HTTP.
type ProjectHandler struct {
	projects ProjectUseCases
}

// NewProjectHandler wires a ProjectHandler.
func NewProjectHandler(projects ProjectUseCases) *ProjectHandler {
	return &ProjectHandler{projects: projects}
}

// CreateProjectRequest is the accepted body of
// POST /api/v1/organizations/:organization_id/projects. The organization comes
// from the path, so it is not part of the body.
type CreateProjectRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ProjectResponse is the wire representation of a project.
type ProjectResponse struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// ListProjectsResponse wraps the collection.
type ListProjectsResponse struct {
	Projects []ProjectResponse `json:"projects"`
}

func toProjectResponse(project domain.Project) ProjectResponse {
	return ProjectResponse{
		ID:             project.ID,
		OrganizationID: project.OrganizationID,
		Name:           project.Name,
		Description:    project.Description,
		CreatedAt:      project.CreatedAt,
	}
}

// Create handles POST /api/v1/organizations/:organization_id/projects.
func (h *ProjectHandler) Create(c *fiber.Ctx) error {
	var req CreateProjectRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	project, err := h.projects.Create(c.UserContext(), service.CreateProjectInput{
		OrganizationID: c.Params(paramOrganizationID),
		Name:           req.Name,
		Description:    req.Description,
	})
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toProjectResponse(*project))
}

// Get handles GET /api/v1/projects/:project_id.
func (h *ProjectHandler) Get(c *fiber.Ctx) error {
	project, err := h.projects.Get(c.UserContext(), c.Params(paramProjectID))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toProjectResponse(*project))
}

// ListByOrganization handles GET /api/v1/organizations/:organization_id/projects.
func (h *ProjectHandler) ListByOrganization(c *fiber.Ctx) error {
	projects, err := h.projects.ListByOrganization(c.UserContext(), c.Params(paramOrganizationID))
	if err != nil {
		return err
	}

	body := ListProjectsResponse{Projects: make([]ProjectResponse, 0, len(projects))}
	for _, project := range projects {
		body.Projects = append(body.Projects, toProjectResponse(project))
	}
	return response.JSON(c, fiber.StatusOK, body)
}

// Delete handles DELETE /api/v1/projects/:project_id.
func (h *ProjectHandler) Delete(c *fiber.Ctx) error {
	if err := h.projects.Delete(c.UserContext(), c.Params(paramProjectID)); err != nil {
		return err
	}
	return response.NoContent(c)
}
