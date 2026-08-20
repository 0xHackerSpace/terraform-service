package handler

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/service"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// UserUseCases is the transport-side view of the user use cases. It is declared
// here, at the consumer, which keeps handler tests free of the real service.
type UserUseCases interface {
	Create(ctx context.Context, in service.CreateUserInput) (*domain.User, error)
	Get(ctx context.Context, id string) (*domain.User, error)
	List(ctx context.Context) ([]domain.User, error)
	Delete(ctx context.Context, id string) error
}

// UserHandler exposes the user resource over HTTP.
type UserHandler struct {
	users UserUseCases
}

// NewUserHandler wires a UserHandler.
func NewUserHandler(users UserUseCases) *UserHandler {
	return &UserHandler{users: users}
}

// CreateUserRequest is the accepted body of POST /api/v1/users. Domain entities
// are never bound directly to a request.
type CreateUserRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// UserResponse is the wire representation of a user.
type UserResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// ListUsersResponse wraps the collection in an object, leaving room for
// pagination metadata without breaking clients.
type ListUsersResponse struct {
	Users []UserResponse `json:"users"`
}

func toUserResponse(user domain.User) UserResponse {
	return UserResponse{
		ID:        user.ID,
		Name:      user.Name,
		Email:     user.Email,
		CreatedAt: user.CreatedAt,
	}
}

// Create handles POST /api/v1/users.
func (h *UserHandler) Create(c *fiber.Ctx) error {
	var req CreateUserRequest
	if err := c.BodyParser(&req); err != nil {
		return &domain.ValidationError{Field: "body", Message: "must be a valid JSON object"}
	}

	user, err := h.users.Create(c.UserContext(), service.CreateUserInput{
		Name:  req.Name,
		Email: req.Email,
	})
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusCreated, toUserResponse(*user))
}

// Get handles GET /api/v1/users/:id.
func (h *UserHandler) Get(c *fiber.Ctx) error {
	user, err := h.users.Get(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	return response.JSON(c, fiber.StatusOK, toUserResponse(*user))
}

// List handles GET /api/v1/users.
func (h *UserHandler) List(c *fiber.Ctx) error {
	users, err := h.users.List(c.UserContext())
	if err != nil {
		return err
	}

	body := ListUsersResponse{Users: make([]UserResponse, 0, len(users))}
	for _, user := range users {
		body.Users = append(body.Users, toUserResponse(user))
	}
	return response.JSON(c, fiber.StatusOK, body)
}

// Delete handles DELETE /api/v1/users/:id.
func (h *UserHandler) Delete(c *fiber.Ctx) error {
	if err := h.users.Delete(c.UserContext(), c.Params("id")); err != nil {
		return err
	}
	return response.NoContent(c)
}
