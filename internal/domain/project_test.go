package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

func TestNewProject(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		id              string
		organizationID  string
		projectName     string
		description     string
		wantField       string
		wantName        string
		wantDescription string
	}{
		{
			name:           "valid project",
			id:             "prj-1",
			organizationID: "org-1",
			projectName:    "Platform Infrastructure",
			description:    "  shared networking  ",
			wantName:       "Platform Infrastructure",
			// A display name may contain spaces; a description is trimmed.
			wantDescription: "shared networking",
		},
		{
			name:           "description is optional",
			id:             "prj-1",
			organizationID: "org-1",
			projectName:    "Platform",
			description:    "",
			wantName:       "Platform",
		},
		{
			name:           "missing organization",
			id:             "prj-1",
			organizationID: "",
			projectName:    "Platform",
			wantField:      "organization_id",
		},
		{
			name:           "empty name",
			id:             "prj-1",
			organizationID: "org-1",
			projectName:    "   ",
			wantField:      "name",
		},
		{
			name:           "name with a newline is rejected",
			id:             "prj-1",
			organizationID: "org-1",
			projectName:    "Platform\nlevel=ERROR msg=forged",
			wantField:      "name",
		},
		{
			name:           "name too long",
			id:             "prj-1",
			organizationID: "org-1",
			projectName:    strings.Repeat("a", 129),
			wantField:      "name",
		},
		{
			name:           "description too long",
			id:             "prj-1",
			organizationID: "org-1",
			projectName:    "Platform",
			description:    strings.Repeat("a", 513),
			wantField:      "description",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			project, err := domain.NewProject(tt.id, tt.organizationID, tt.projectName, tt.description, now)

			if tt.wantField != "" {
				assertValidationError(t, err, tt.wantField)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if project.Name != tt.wantName {
				t.Errorf("name = %q, want %q", project.Name, tt.wantName)
			}
			if project.Description != tt.wantDescription {
				t.Errorf("description = %q, want %q", project.Description, tt.wantDescription)
			}
		})
	}
}

func TestNewProjectRequiresACreationTime(t *testing.T) {
	t.Parallel()

	_, err := domain.NewProject("prj-1", "org-1", "Platform", "", time.Time{})
	assertValidationError(t, err, "created_at")
}
