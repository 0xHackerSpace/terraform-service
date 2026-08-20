package handler

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/service"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// ModuleUseCases is the transport's view of the registry module use cases.
type ModuleUseCases interface {
	Create(ctx context.Context, in service.CreateModuleInput) (*domain.Module, error)
	Get(ctx context.Context, id string) (*domain.Module, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.Module, error)
	PublishVersion(ctx context.Context, id, version string) (*domain.Module, error)
	Delete(ctx context.Context, id string) error
}

// ModuleHandler exposes the registry module resource over HTTP.
type ModuleHandler struct {
	modules ModuleUseCases
}

// NewModuleHandler wires a ModuleHandler.
func NewModuleHandler(modules ModuleUseCases) *ModuleHandler {
	return &ModuleHandler{modules: modules}
}

// CreateModuleRequest is the accepted body of
// POST /api/v1/organizations/:organization_id/modules.
type CreateModuleRequest struct {
	Namespace   string   `json:"namespace"`
	Name        string   `json:"name"`
	Provider    string   `json:"provider"`
	Description string   `json:"description"`
	Versions    []string `json:"versions"`
}

// PublishModuleVersionRequest is the accepted body of
// POST /api/v1/modules/:module_id/versions.
type PublishModuleVersionRequest struct {
	Version string `json:"version"`
}

// ModuleResponse is the wire representation of a registry module.
type ModuleResponse struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	Namespace      string `json:"namespace"`
	Name           string `json:"name"`
	Provider       string `json:"provider"`
	Description    string `json:"description,omitempty"`
	// Source is the address a configuration uses: namespace/name/provider.
	Source string `json:"source"`
	// Versions are ordered oldest first; LatestVersion is omitted until the
	// first release is published.
	Versions      []string  `json:"versions"`
	LatestVersion string    `json:"latest_version,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// ListModulesResponse wraps the collection.
type ListModulesResponse struct {
	Modules []ModuleResponse `json:"modules"`
}

func toModuleResponse(module domain.Module) ModuleResponse {
	versions := module.Versions
	if versions == nil {
		versions = []string{}
	}
	latest, _ := module.LatestVersion()

	return ModuleResponse{
		ID:             module.ID,
		OrganizationID: module.OrganizationID,
		Namespace:      module.Namespace,
		Name:           module.Name,
		Provider:       module.Provider,
		Description:    module.Description,
		Source:         module.Source(),
		Versions:       versions,
		LatestVersion:  latest,
		CreatedAt:      module.CreatedAt,
	}
}

// Create handles POST /api/v1/organizations/:organization_id/modules.
func (h *ModuleHandler) Create(c *fiber.Ctx) error {
	var req CreateModuleRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	module, err := h.modules.Create(c.UserContext(), service.CreateModuleInput{
		OrganizationID: c.Params(paramOrganizationID),
		Namespace:      req.Namespace,
		Name:           req.Name,
		Provider:       req.Provider,
		Description:    req.Description,
		Versions:       req.Versions,
	})
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toModuleResponse(*module))
}

// Get handles GET /api/v1/modules/:module_id.
func (h *ModuleHandler) Get(c *fiber.Ctx) error {
	module, err := h.modules.Get(c.UserContext(), c.Params(paramModuleID))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toModuleResponse(*module))
}

// ListByOrganization handles GET /api/v1/organizations/:organization_id/modules.
func (h *ModuleHandler) ListByOrganization(c *fiber.Ctx) error {
	modules, err := h.modules.ListByOrganization(c.UserContext(), c.Params(paramOrganizationID))
	if err != nil {
		return err
	}

	body := ListModulesResponse{Modules: make([]ModuleResponse, 0, len(modules))}
	for _, module := range modules {
		body.Modules = append(body.Modules, toModuleResponse(module))
	}
	return response.JSON(c, fiber.StatusOK, body)
}

// PublishVersion handles POST /api/v1/modules/:module_id/versions.
func (h *ModuleHandler) PublishVersion(c *fiber.Ctx) error {
	var req PublishModuleVersionRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	module, err := h.modules.PublishVersion(c.UserContext(), c.Params(paramModuleID), req.Version)
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toModuleResponse(*module))
}

// Delete handles DELETE /api/v1/modules/:module_id.
func (h *ModuleHandler) Delete(c *fiber.Ctx) error {
	if err := h.modules.Delete(c.UserContext(), c.Params(paramModuleID)); err != nil {
		return err
	}
	return response.NoContent(c)
}
