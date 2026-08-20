package handler

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/service"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// RunUseCases is the transport's view of the run use cases.
type RunUseCases interface {
	Create(ctx context.Context, in service.CreateRunInput) (*domain.Run, error)
	Get(ctx context.Context, id string) (*domain.Run, error)
	ListByWorkspace(ctx context.Context, workspaceID string) ([]domain.Run, error)
	Transition(ctx context.Context, id string, next domain.RunStatus) (*domain.Run, error)
}

// RunHandler exposes the run resource over HTTP.
type RunHandler struct {
	runs RunUseCases
}

// NewRunHandler wires a RunHandler.
func NewRunHandler(runs RunUseCases) *RunHandler {
	return &RunHandler{runs: runs}
}

// CreateRunRequest is the accepted body of
// POST /api/v1/workspaces/:workspace_id/runs.
//
// auto_apply is absent on purpose: it is inherited from the workspace, so a
// caller cannot bypass the workspace's setting per run.
type CreateRunRequest struct {
	Message   string `json:"message"`
	IsDestroy bool   `json:"is_destroy"`
	CreatedBy string `json:"created_by"`
}

// TransitionRunRequest is the accepted body of
// POST /api/v1/runs/:run_id/transition.
type TransitionRunRequest struct {
	Status string `json:"status"`
}

// RunResponse is the wire representation of a run.
type RunResponse struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Status      string    `json:"status"`
	Message     string    `json:"message,omitempty"`
	IsDestroy   bool      `json:"is_destroy"`
	AutoApply   bool      `json:"auto_apply"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ListRunsResponse wraps the collection.
type ListRunsResponse struct {
	Runs []RunResponse `json:"runs"`
}

func toRunResponse(run domain.Run) RunResponse {
	return RunResponse{
		ID:          run.ID,
		WorkspaceID: run.WorkspaceID,
		Status:      run.Status.String(),
		Message:     run.Message,
		IsDestroy:   run.IsDestroy,
		AutoApply:   run.AutoApply,
		CreatedBy:   run.CreatedBy,
		CreatedAt:   run.CreatedAt,
		UpdatedAt:   run.UpdatedAt,
	}
}

// Create handles POST /api/v1/workspaces/:workspace_id/runs.
func (h *RunHandler) Create(c *fiber.Ctx) error {
	var req CreateRunRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	run, err := h.runs.Create(c.UserContext(), service.CreateRunInput{
		WorkspaceID: c.Params(paramWorkspaceID),
		Message:     req.Message,
		IsDestroy:   req.IsDestroy,
		CreatedBy:   req.CreatedBy,
	})
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toRunResponse(*run))
}

// Get handles GET /api/v1/runs/:run_id.
func (h *RunHandler) Get(c *fiber.Ctx) error {
	run, err := h.runs.Get(c.UserContext(), c.Params(paramRunID))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toRunResponse(*run))
}

// ListByWorkspace handles GET /api/v1/workspaces/:workspace_id/runs.
func (h *RunHandler) ListByWorkspace(c *fiber.Ctx) error {
	runs, err := h.runs.ListByWorkspace(c.UserContext(), c.Params(paramWorkspaceID))
	if err != nil {
		return err
	}

	body := ListRunsResponse{Runs: make([]RunResponse, 0, len(runs))}
	for _, run := range runs {
		body.Runs = append(body.Runs, toRunResponse(run))
	}
	return response.JSON(c, fiber.StatusOK, body)
}

// Transition handles POST /api/v1/runs/:run_id/transition.
//
// It is a single action endpoint rather than a general update: a run's status
// is the only mutable part of it, and the domain decides which moves are legal.
func (h *RunHandler) Transition(c *fiber.Ctx) error {
	var req TransitionRunRequest
	if err := c.BodyParser(&req); err != nil {
		return errInvalidBody
	}

	run, err := h.runs.Transition(c.UserContext(), c.Params(paramRunID), domain.RunStatus(req.Status))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toRunResponse(*run))
}
