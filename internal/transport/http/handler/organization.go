package handler

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/service"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// OrganizationUseCases is the transport's view of the organization use cases,
// declared here at the consumer.
type OrganizationUseCases interface {
	Create(ctx context.Context, in service.CreateOrganizationInput) (*domain.Organization, error)
	Get(ctx context.Context, id string) (*domain.Organization, error)
	List(ctx context.Context) ([]domain.Organization, error)
	Delete(ctx context.Context, id string) error
}

// OrganizationHandler exposes the organization resource over HTTP.
type OrganizationHandler struct {
	organizations OrganizationUseCases
}

// NewOrganizationHandler wires an OrganizationHandler.
func NewOrganizationHandler(organizations OrganizationUseCases) *OrganizationHandler {
	return &OrganizationHandler{organizations: organizations}
}

// CreateOrganizationRequest is the accepted body of POST /api/v1/organizations.
type CreateOrganizationRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// OrganizationResponse is the wire representation of an organization.
type OrganizationResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// ListOrganizationsResponse wraps the collection so pagination metadata can be
// added without breaking clients.
type ListOrganizationsResponse struct {
	Organizations []OrganizationResponse `json:"organizations"`
}

func toOrganizationResponse(org domain.Organization) OrganizationResponse {
	return OrganizationResponse{
		ID:        org.ID,
		Name:      org.Name,
		Email:     org.Email,
		CreatedAt: org.CreatedAt,
	}
}

// Create handles POST /api/v1/organizations.
func (h *OrganizationHandler) Create(c *fiber.Ctx) error {
	var req CreateOrganizationRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	org, err := h.organizations.Create(c.UserContext(), service.CreateOrganizationInput{
		Name:  req.Name,
		Email: req.Email,
	})
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toOrganizationResponse(*org))
}

// Get handles GET /api/v1/organizations/:organization_id.
func (h *OrganizationHandler) Get(c *fiber.Ctx) error {
	org, err := h.organizations.Get(c.UserContext(), c.Params(paramOrganizationID))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toOrganizationResponse(*org))
}

// List handles GET /api/v1/organizations.
func (h *OrganizationHandler) List(c *fiber.Ctx) error {
	orgs, err := h.organizations.List(c.UserContext())
	if err != nil {
		return err
	}

	body := ListOrganizationsResponse{Organizations: make([]OrganizationResponse, 0, len(orgs))}
	for _, org := range orgs {
		body.Organizations = append(body.Organizations, toOrganizationResponse(org))
	}
	return response.JSON(c, fiber.StatusOK, body)
}

// Delete handles DELETE /api/v1/organizations/:organization_id.
func (h *OrganizationHandler) Delete(c *fiber.Ctx) error {
	if err := h.organizations.Delete(c.UserContext(), c.Params(paramOrganizationID)); err != nil {
		return err
	}
	return response.NoContent(c)
}
