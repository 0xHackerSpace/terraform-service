package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

func TestNewOrganization(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		id        string
		orgName   string
		email     string
		createdAt time.Time
		wantField string
		wantName  string
		wantEmail string
	}{
		{
			name:      "valid organization",
			id:        "org-1",
			orgName:   "acme-corp",
			email:     "ops@example.com",
			createdAt: now,
			wantName:  "acme-corp",
			wantEmail: "ops@example.com",
		},
		{
			name:      "email is normalised",
			id:        "org-1",
			orgName:   "  acme-corp  ",
			email:     " OPS@Example.COM ",
			createdAt: now,
			wantName:  "acme-corp",
			wantEmail: "ops@example.com",
		},
		{
			name:      "empty id",
			id:        "",
			orgName:   "acme-corp",
			email:     "ops@example.com",
			createdAt: now,
			wantField: "id",
		},
		{
			name:      "id with unsafe characters",
			id:        "org 1/../etc",
			orgName:   "acme-corp",
			email:     "ops@example.com",
			createdAt: now,
			wantField: "id",
		},
		{
			name:      "empty name",
			id:        "org-1",
			orgName:   "   ",
			email:     "ops@example.com",
			createdAt: now,
			wantField: "name",
		},
		{
			name:      "email too long",
			id:        "org-1",
			orgName:   "acme-corp",
			email:     strings.Repeat("a", 250) + "@example.com",
			createdAt: now,
			wantField: "email",
		},
		{
			name:      "name too short",
			id:        "org-1",
			orgName:   "ab",
			email:     "ops@example.com",
			createdAt: now,
			wantField: "name",
		},
		{
			name:      "name with spaces is not addressable",
			id:        "org-1",
			orgName:   "acme corp",
			email:     "ops@example.com",
			createdAt: now,
			wantField: "name",
		},
		{
			name:      "name may not start with a hyphen",
			id:        "org-1",
			orgName:   "-acme",
			email:     "ops@example.com",
			createdAt: now,
			wantField: "name",
		},
		{
			name:      "name too long",
			id:        "org-1",
			orgName:   strings.Repeat("a", 91),
			email:     "ops@example.com",
			createdAt: now,
			wantField: "name",
		},
		{
			name:      "invalid email",
			id:        "org-1",
			orgName:   "acme-corp",
			email:     "not-an-email",
			createdAt: now,
			wantField: "email",
		},
		{
			name:      "zero creation time",
			id:        "org-1",
			orgName:   "acme-corp",
			email:     "ops@example.com",
			createdAt: time.Time{},
			wantField: "created_at",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			org, err := domain.NewOrganization(tt.id, tt.orgName, tt.email, tt.createdAt)

			if tt.wantField != "" {
				assertValidationError(t, err, tt.wantField)
				if org != nil {
					t.Errorf("organization = %+v, want nil on error", org)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if org.Name != tt.wantName {
				t.Errorf("name = %q, want %q", org.Name, tt.wantName)
			}
			if org.Email != tt.wantEmail {
				t.Errorf("email = %q, want %q", org.Email, tt.wantEmail)
			}
			if org.CreatedAt.Location() != time.UTC {
				t.Errorf("createdAt location = %v, want UTC", org.CreatedAt.Location())
			}
		})
	}
}

// assertValidationError checks that err wraps ErrInvalidInput and blames the
// expected field. Every constructor in the domain reports failures this way.
func assertValidationError(t *testing.T, err error, wantField string) {
	t.Helper()

	if err == nil {
		t.Fatalf("error = nil, want a validation error on %q", wantField)
	}
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("error = %v, want it to wrap ErrInvalidInput", err)
	}
	var validationErr *domain.ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("error = %v, want a *domain.ValidationError", err)
	}
	if validationErr.Field != wantField {
		t.Errorf("field = %q, want %q", validationErr.Field, wantField)
	}
}
