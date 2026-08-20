package handler

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/service"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// VariableSetUseCases is the transport's view of the variable set use cases.
type VariableSetUseCases interface {
	Create(ctx context.Context, in service.CreateVariableSetInput) (*domain.VariableSet, error)
	Get(ctx context.Context, id string) (*domain.VariableSet, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.VariableSet, error)
	Delete(ctx context.Context, id string) error
}

// VariableSetHandler exposes the variable set resource over HTTP.
type VariableSetHandler struct {
	variableSets VariableSetUseCases
}

// NewVariableSetHandler wires a VariableSetHandler.
func NewVariableSetHandler(variableSets VariableSetUseCases) *VariableSetHandler {
	return &VariableSetHandler{variableSets: variableSets}
}

// VariableRequest is one variable of a set, as submitted.
type VariableRequest struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Category  string `json:"category"`
	Sensitive bool   `json:"sensitive"`
	HCL       bool   `json:"hcl"`
}

// CreateVariableSetRequest is the accepted body of
// POST /api/v1/organizations/:organization_id/variable-sets.
type CreateVariableSetRequest struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Global      bool              `json:"global"`
	Variables   []VariableRequest `json:"variables"`
}

// VariableResponse is the wire representation of a variable.
//
// Value is omitted entirely when the variable is sensitive: a secret is
// write-only over the API, and omitting the field is unambiguous in a way that
// an empty string is not.
type VariableResponse struct {
	Key       string `json:"key"`
	Value     string `json:"value,omitempty"`
	Category  string `json:"category"`
	Sensitive bool   `json:"sensitive"`
	HCL       bool   `json:"hcl"`
}

// VariableSetResponse is the wire representation of a variable set.
type VariableSetResponse struct {
	ID             string             `json:"id"`
	OrganizationID string             `json:"organization_id"`
	Name           string             `json:"name"`
	Description    string             `json:"description,omitempty"`
	Global         bool               `json:"global"`
	Variables      []VariableResponse `json:"variables"`
	CreatedAt      time.Time          `json:"created_at"`
}

// ListVariableSetsResponse wraps the collection.
type ListVariableSetsResponse struct {
	VariableSets []VariableSetResponse `json:"variable_sets"`
}

func toVariableResponse(variable domain.Variable) VariableResponse {
	out := VariableResponse{
		Key:       variable.Key,
		Category:  variable.Category.String(),
		Sensitive: variable.Sensitive,
		HCL:       variable.HCL,
	}
	if !variable.Sensitive {
		out.Value = variable.Value
	}
	return out
}

func toVariableSetResponse(set domain.VariableSet) VariableSetResponse {
	variables := make([]VariableResponse, 0, len(set.Variables))
	for _, variable := range set.Variables {
		variables = append(variables, toVariableResponse(variable))
	}
	return VariableSetResponse{
		ID:             set.ID,
		OrganizationID: set.OrganizationID,
		Name:           set.Name,
		Description:    set.Description,
		Global:         set.Global,
		Variables:      variables,
		CreatedAt:      set.CreatedAt,
	}
}

// Create handles POST /api/v1/organizations/:organization_id/variable-sets.
func (h *VariableSetHandler) Create(c *fiber.Ctx) error {
	var req CreateVariableSetRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	variables := make([]service.VariableInput, 0, len(req.Variables))
	for _, variable := range req.Variables {
		variables = append(variables, service.VariableInput{
			Key:       variable.Key,
			Value:     variable.Value,
			Category:  variable.Category,
			Sensitive: variable.Sensitive,
			HCL:       variable.HCL,
		})
	}

	set, err := h.variableSets.Create(c.UserContext(), service.CreateVariableSetInput{
		OrganizationID: c.Params(paramOrganizationID),
		Name:           req.Name,
		Description:    req.Description,
		Global:         req.Global,
		Variables:      variables,
	})
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toVariableSetResponse(*set))
}

// Get handles GET /api/v1/variable-sets/:variable_set_id.
func (h *VariableSetHandler) Get(c *fiber.Ctx) error {
	set, err := h.variableSets.Get(c.UserContext(), c.Params(paramVariableSetID))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toVariableSetResponse(*set))
}

// ListByOrganization handles
// GET /api/v1/organizations/:organization_id/variable-sets.
func (h *VariableSetHandler) ListByOrganization(c *fiber.Ctx) error {
	sets, err := h.variableSets.ListByOrganization(c.UserContext(), c.Params(paramOrganizationID))
	if err != nil {
		return err
	}

	body := ListVariableSetsResponse{VariableSets: make([]VariableSetResponse, 0, len(sets))}
	for _, set := range sets {
		body.VariableSets = append(body.VariableSets, toVariableSetResponse(set))
	}
	return response.JSON(c, fiber.StatusOK, body)
}

// Delete handles DELETE /api/v1/variable-sets/:variable_set_id.
func (h *VariableSetHandler) Delete(c *fiber.Ctx) error {
	if err := h.variableSets.Delete(c.UserContext(), c.Params(paramVariableSetID)); err != nil {
		return err
	}
	return response.NoContent(c)
}
