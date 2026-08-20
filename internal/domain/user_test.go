package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

func TestNewUser(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		id        string
		userName  string
		email     string
		createdAt time.Time
		wantErr   error
		wantField string
		wantName  string
		wantEmail string
	}{
		{
			name:      "valid user",
			id:        "id-1",
			userName:  "Ada Lovelace",
			email:     "ada@example.com",
			createdAt: now,
			wantName:  "Ada Lovelace",
			wantEmail: "ada@example.com",
		},
		{
			name:      "email is normalised and trimmed",
			id:        "id-1",
			userName:  "  Ada  ",
			email:     "  ADA@Example.COM ",
			createdAt: now,
			wantName:  "Ada",
			wantEmail: "ada@example.com",
		},
		{
			name:      "empty id",
			id:        "",
			userName:  "Ada",
			email:     "ada@example.com",
			createdAt: now,
			wantErr:   domain.ErrInvalidInput,
			wantField: "id",
		},
		{
			name:      "empty name",
			id:        "id-1",
			userName:  "   ",
			email:     "ada@example.com",
			createdAt: now,
			wantErr:   domain.ErrInvalidInput,
			wantField: "name",
		},
		{
			name:      "name too long",
			id:        "id-1",
			userName:  strings.Repeat("a", 129),
			email:     "ada@example.com",
			createdAt: now,
			wantErr:   domain.ErrInvalidInput,
			wantField: "name",
		},
		{
			name:      "email without domain",
			id:        "id-1",
			userName:  "Ada",
			email:     "ada@example",
			createdAt: now,
			wantErr:   domain.ErrInvalidInput,
			wantField: "email",
		},
		{
			name:      "email without at sign",
			id:        "id-1",
			userName:  "Ada",
			email:     "ada.example.com",
			createdAt: now,
			wantErr:   domain.ErrInvalidInput,
			wantField: "email",
		},
		{
			name:      "empty email",
			id:        "id-1",
			userName:  "Ada",
			email:     "",
			createdAt: now,
			wantErr:   domain.ErrInvalidInput,
			wantField: "email",
		},
		{
			name:      "zero creation time",
			id:        "id-1",
			userName:  "Ada",
			email:     "ada@example.com",
			createdAt: time.Time{},
			wantErr:   domain.ErrInvalidInput,
			wantField: "created_at",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			user, err := domain.NewUser(tt.id, tt.userName, tt.email, tt.createdAt)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want it to wrap %v", err, tt.wantErr)
				}
				var validationErr *domain.ValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("error = %v, want a *domain.ValidationError", err)
				}
				if validationErr.Field != tt.wantField {
					t.Errorf("field = %q, want %q", validationErr.Field, tt.wantField)
				}
				if user != nil {
					t.Errorf("user = %+v, want nil on error", user)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if user.Name != tt.wantName {
				t.Errorf("name = %q, want %q", user.Name, tt.wantName)
			}
			if user.Email != tt.wantEmail {
				t.Errorf("email = %q, want %q", user.Email, tt.wantEmail)
			}
			if !user.CreatedAt.Equal(tt.createdAt) {
				t.Errorf("createdAt = %v, want %v", user.CreatedAt, tt.createdAt)
			}
		})
	}
}
