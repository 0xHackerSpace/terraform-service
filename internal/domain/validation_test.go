package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

// The validation helpers are unexported, so they are exercised through the
// constructors that use them — which is also how callers meet them.

func TestIdentifierValidationEdges(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		id        string
		wantField string
	}{
		{name: "a uuid is accepted", id: "54eb7a11-df77-4f9a-9702-aaadc0b1d620"},
		{name: "a prefixed id is accepted", id: "ws-Abc.123_x"},
		{name: "an id is trimmed", id: "  org-1  "},
		{name: "an id may not exceed 64 characters", id: strings.Repeat("a", 65), wantField: "id"},
		{name: "an id may not contain a slash", id: "org/1", wantField: "id"},
		{name: "an id may not contain a space", id: "org 1", wantField: "id"},
		{name: "an id may not start with a hyphen", id: "-org1", wantField: "id"},
		{name: "an interior newline is rejected", id: "org\n1", wantField: "id"},
		// Surrounding whitespace, newlines included, is trimmed before
		// validation rather than rejected: the stored value is still safe.
		{name: "a trailing newline is trimmed away", id: "org-1\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			project, err := domain.NewProject(tt.id, "org-1", "Platform", "", now)

			if tt.wantField != "" {
				assertValidationError(t, err, tt.wantField)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if project.ID != strings.TrimSpace(tt.id) {
				t.Errorf("id = %q, want %q", project.ID, strings.TrimSpace(tt.id))
			}
		})
	}
}

func TestDisplayNameRejectsUnprintableInput(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		value string
	}{
		{name: "invalid utf-8", value: "Platform \xff\xfe"},
		{name: "a tab", value: "Platform\tteam"},
		{name: "an interior carriage return", value: "Platform\rteam"},
		{name: "a null byte", value: "Platform\x00"},
		{name: "an escape sequence", value: "Platform\x1b[31m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := domain.NewProject("prj-1", "org-1", tt.value, "", now)
			assertValidationError(t, err, "name")
		})
	}
}

func TestDisplayNameAcceptsUnicode(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	project, err := domain.NewProject("prj-1", "org-1", "Infraestrutura Compartilhada ✅", "", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if project.Name != "Infraestrutura Compartilhada ✅" {
		t.Errorf("name = %q, want the unicode name preserved", project.Name)
	}
}

// TestDisplayNameLengthIsCountedInRunes guards against a byte-length check,
// which would reject a legitimate multi-byte name well before the limit.
func TestDisplayNameLengthIsCountedInRunes(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	// 128 runes, but well over 128 bytes.
	name := strings.Repeat("é", 128)
	if _, err := domain.NewProject("prj-1", "org-1", name, "", now); err != nil {
		t.Fatalf("a 128-rune name should be accepted: %v", err)
	}
	if _, err := domain.NewProject("prj-1", "org-1", name+"é", "", now); err == nil {
		t.Fatal("a 129-rune name should be rejected")
	}
}

func TestWorkingDirectoryValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "empty is allowed", input: "", want: ""},
		{name: "a plain relative path", input: "infra", want: "infra"},
		{name: "a nested path", input: "infra/environments/prod", want: "infra/environments/prod"},
		{name: "a dot prefix is cleaned", input: "./infra", want: "infra"},
		{name: "a bare dot means the root", input: ".", want: ""},
		{name: "a trailing slash is cleaned", input: "infra/", want: "infra"},
		{name: "an inner traversal that stays inside is allowed", input: "infra/prod/../staging", want: "infra/staging"},
		{name: "an absolute path", input: "/etc/terraform", wantErr: true},
		{name: "a bare traversal", input: "..", wantErr: true},
		{name: "a leading traversal", input: "../secrets", wantErr: true},
		{name: "a traversal that escapes", input: "infra/../../secrets", wantErr: true},
		{name: "a windows separator", input: `infra\prod`, wantErr: true},
		{name: "a control character", input: "infra\nprod", wantErr: true},
		{name: "too long", input: strings.Repeat("a", 256), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			params := validWorkspaceParams()
			params.WorkingDirectory = tt.input

			workspace, err := domain.NewWorkspace(params)

			if tt.wantErr {
				assertValidationError(t, err, "working_directory")
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if workspace.WorkingDirectory != tt.want {
				t.Errorf("workingDirectory = %q, want %q", workspace.WorkingDirectory, tt.want)
			}
		})
	}
}

func TestVersionParsing(t *testing.T) {
	t.Parallel()

	valid := []struct {
		input string
		want  string
	}{
		{"1.9.5", "1.9.5"},
		{"v1.9.5", "1.9.5"},
		{" 1.9.5 ", "1.9.5"},
		{"0.0.0", "0.0.0"},
		{"01.02.03", "1.2.3"}, // leading zeros are normalised away
		{"10.20.30", "10.20.30"},
	}

	for _, tt := range valid {
		t.Run("accepts "+tt.input, func(t *testing.T) {
			t.Parallel()

			params := validWorkspaceParams()
			params.TerraformVersion = tt.input

			workspace, err := domain.NewWorkspace(params)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if workspace.TerraformVersion != tt.want {
				t.Errorf("terraformVersion = %q, want %q", workspace.TerraformVersion, tt.want)
			}
		})
	}

	invalid := []string{
		"1", "1.9", "1.9.5.2", "1..5", "a.b.c", "1.9.x",
		"-1.0.0", "1.-9.5", "1.9.+5", "1.9.5-beta1", "1.9.5+build", "..", "v",
	}

	for _, input := range invalid {
		t.Run("rejects "+input, func(t *testing.T) {
			t.Parallel()

			params := validWorkspaceParams()
			params.TerraformVersion = input

			_, err := domain.NewWorkspace(params)
			assertValidationError(t, err, "terraform_version")
		})
	}
}
