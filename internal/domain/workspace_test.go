package domain_test

import (
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

func validWorkspaceParams() domain.WorkspaceParams {
	return domain.WorkspaceParams{
		ID:               "ws-1",
		OrganizationID:   "org-1",
		ProjectID:        "prj-1",
		Name:             "production-network",
		TerraformVersion: "1.9.5",
		ExecutionMode:    domain.ExecutionModeRemote,
		CreatedAt:        time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC),
	}
}

func TestNewWorkspace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		mutate    func(p *domain.WorkspaceParams)
		wantField string
		assert    func(t *testing.T, w *domain.Workspace)
	}{
		{
			name:   "valid workspace",
			mutate: func(*domain.WorkspaceParams) {},
			assert: func(t *testing.T, w *domain.Workspace) {
				if w.TerraformVersion != "1.9.5" {
					t.Errorf("terraformVersion = %q, want %q", w.TerraformVersion, "1.9.5")
				}
				if w.TracksLatestTerraform() {
					t.Error("TracksLatestTerraform() = true, want false for a pinned version")
				}
			},
		},
		{
			name: "execution mode defaults to remote",
			mutate: func(p *domain.WorkspaceParams) {
				p.ExecutionMode = ""
			},
			assert: func(t *testing.T, w *domain.Workspace) {
				if w.ExecutionMode != domain.ExecutionModeRemote {
					t.Errorf("executionMode = %q, want remote", w.ExecutionMode)
				}
			},
		},
		{
			name: "terraform version defaults to latest",
			mutate: func(p *domain.WorkspaceParams) {
				p.TerraformVersion = ""
			},
			assert: func(t *testing.T, w *domain.Workspace) {
				if !w.TracksLatestTerraform() {
					t.Errorf("terraformVersion = %q, want %q", w.TerraformVersion, "latest")
				}
			},
		},
		{
			name: "a v prefix is normalised away",
			mutate: func(p *domain.WorkspaceParams) {
				p.TerraformVersion = "v1.10.0"
			},
			assert: func(t *testing.T, w *domain.Workspace) {
				if w.TerraformVersion != "1.10.0" {
					t.Errorf("terraformVersion = %q, want %q", w.TerraformVersion, "1.10.0")
				}
			},
		},
		{
			name: "latest is accepted case-insensitively",
			mutate: func(p *domain.WorkspaceParams) {
				p.TerraformVersion = "Latest"
			},
			assert: func(t *testing.T, w *domain.Workspace) {
				if !w.TracksLatestTerraform() {
					t.Errorf("terraformVersion = %q, want %q", w.TerraformVersion, "latest")
				}
			},
		},
		{
			name: "a working directory is cleaned",
			mutate: func(p *domain.WorkspaceParams) {
				p.WorkingDirectory = "./infra/./prod"
			},
			assert: func(t *testing.T, w *domain.Workspace) {
				if w.WorkingDirectory != "infra/prod" {
					t.Errorf("workingDirectory = %q, want %q", w.WorkingDirectory, "infra/prod")
				}
			},
		},
		{
			name: "missing project",
			mutate: func(p *domain.WorkspaceParams) {
				p.ProjectID = ""
			},
			wantField: "project_id",
		},
		{
			name: "missing organization",
			mutate: func(p *domain.WorkspaceParams) {
				p.OrganizationID = ""
			},
			wantField: "organization_id",
		},
		{
			name: "name with spaces is not addressable",
			mutate: func(p *domain.WorkspaceParams) {
				p.Name = "production network"
			},
			wantField: "name",
		},
		{
			name: "unknown execution mode",
			mutate: func(p *domain.WorkspaceParams) {
				p.ExecutionMode = domain.ExecutionMode("kubernetes")
			},
			wantField: "execution_mode",
		},
		{
			name: "incomplete terraform version",
			mutate: func(p *domain.WorkspaceParams) {
				p.TerraformVersion = "1.9"
			},
			wantField: "terraform_version",
		},
		{
			name: "pre-release terraform version is not supported",
			mutate: func(p *domain.WorkspaceParams) {
				p.TerraformVersion = "1.9.0-beta1"
			},
			wantField: "terraform_version",
		},
		{
			name: "absolute working directory",
			mutate: func(p *domain.WorkspaceParams) {
				p.WorkingDirectory = "/etc/terraform"
			},
			wantField: "working_directory",
		},
		{
			name: "working directory escaping the root",
			mutate: func(p *domain.WorkspaceParams) {
				p.WorkingDirectory = "infra/../../etc"
			},
			wantField: "working_directory",
		},
		{
			name: "zero creation time",
			mutate: func(p *domain.WorkspaceParams) {
				p.CreatedAt = time.Time{}
			},
			wantField: "created_at",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			params := validWorkspaceParams()
			tt.mutate(&params)

			workspace, err := domain.NewWorkspace(params)

			if tt.wantField != "" {
				assertValidationError(t, err, tt.wantField)
				if workspace != nil {
					t.Errorf("workspace = %+v, want nil on error", workspace)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.assert(t, workspace)
		})
	}
}

func TestExecutionModeValid(t *testing.T) {
	t.Parallel()

	for _, mode := range []domain.ExecutionMode{
		domain.ExecutionModeRemote, domain.ExecutionModeLocal, domain.ExecutionModeAgent,
	} {
		if !mode.Valid() {
			t.Errorf("%q.Valid() = false, want true", mode)
		}
		if mode.String() != string(mode) {
			t.Errorf("String() = %q, want %q", mode.String(), string(mode))
		}
	}
	for _, mode := range []domain.ExecutionMode{"", "REMOTE", "kubernetes"} {
		if mode.Valid() {
			t.Errorf("%q.Valid() = true, want false", mode)
		}
	}
}
