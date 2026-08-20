package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/repository/memory"
	"github.com/0xhackerspace/terraform-service/internal/service"
)

// platform wires the Terraform services over the real in-memory adapters. The
// adapters are cheap and deterministic, so using them keeps these tests about
// the use cases rather than about a pile of stubs; doubles appear only where a
// failure path cannot be produced otherwise.
type platform struct {
	organizations *service.OrganizationService
	projects      *service.ProjectService
	workspaces    *service.WorkspaceService
	runs          *service.RunService
	variableSets  *service.VariableSetService
	modules       *service.ModuleService
}

func newPlatform(t *testing.T) platform {
	t.Helper()

	organizationRepository := memory.NewOrganizationRepository()
	projectRepository := memory.NewProjectRepository()
	workspaceRepository := memory.NewWorkspaceRepository()
	runRepository := memory.NewRunRepository()
	variableSetRepository := memory.NewVariableSetRepository()
	moduleRepository := memory.NewModuleRepository()

	return platform{
		organizations: service.NewOrganizationService(organizationRepository, []service.Dependents{
			{Label: "projects", Count: projectRepository.CountByOrganization},
			{Label: "variable sets", Count: variableSetRepository.CountByOrganization},
			{Label: "modules", Count: moduleRepository.CountByOrganization},
		}, nil, nil),
		projects: service.NewProjectService(projectRepository, organizationRepository.Exists,
			[]service.Dependents{{Label: "workspaces", Count: workspaceRepository.CountByProject}}, nil, nil),
		workspaces: service.NewWorkspaceService(workspaceRepository, projectRepository.FindByID,
			[]service.Dependents{{Label: "runs", Count: runRepository.CountByWorkspace}}, nil, nil),
		runs:         service.NewRunService(runRepository, workspaceRepository.FindByID, nil, nil),
		variableSets: service.NewVariableSetService(variableSetRepository, organizationRepository.Exists, nil, nil),
		modules:      service.NewModuleService(moduleRepository, organizationRepository.Exists, nil, nil),
	}
}

// seed builds the organization → project → workspace spine.
func (p platform) seed(t *testing.T) (org *domain.Organization, project *domain.Project, workspace *domain.Workspace) {
	t.Helper()

	ctx := context.Background()

	org, err := p.organizations.Create(ctx, service.CreateOrganizationInput{
		Name: "acme-corp", Email: "ops@acme.com",
	})
	if err != nil {
		t.Fatalf("seed organization: %v", err)
	}
	project, err = p.projects.Create(ctx, service.CreateProjectInput{
		OrganizationID: org.ID, Name: "Platform Infra",
	})
	if err != nil {
		t.Fatalf("seed project: %v", err)
	}
	workspace, err = p.workspaces.Create(ctx, service.CreateWorkspaceInput{
		ProjectID: project.ID, Name: "production-network", AutoApply: true,
	})
	if err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	return org, project, workspace
}

func TestOrganizationService(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)

	org, err := p.organizations.Create(ctx, service.CreateOrganizationInput{
		Name: "acme-corp", Email: "ops@acme.com",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	found, err := p.organizations.Get(ctx, org.ID)
	if err != nil || found.ID != org.ID {
		t.Fatalf("get = %v, %v; want the created organization", found, err)
	}

	if _, err := p.organizations.Get(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("get missing: error = %v, want ErrNotFound", err)
	}
	if _, err := p.organizations.Get(ctx, "  "); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("get blank: error = %v, want ErrInvalidInput", err)
	}

	orgs, err := p.organizations.List(ctx)
	if err != nil || len(orgs) != 1 {
		t.Fatalf("list = %v, %v; want one organization", orgs, err)
	}

	if _, err := p.organizations.Create(ctx, service.CreateOrganizationInput{
		Name: "ACME-CORP", Email: "other@acme.com",
	}); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate name: error = %v, want ErrAlreadyExists", err)
	}

	if err := p.organizations.Delete(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("delete missing: error = %v, want ErrNotFound", err)
	}
	if err := p.organizations.Delete(ctx, org.ID); err != nil {
		t.Errorf("delete: %v", err)
	}
}

func TestProjectServiceRequiresItsOrganization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)

	_, err := p.projects.Create(ctx, service.CreateProjectInput{OrganizationID: "org-missing", Name: "P"})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("create under a missing organization: error = %v, want ErrNotFound", err)
	}

	_, err = p.projects.Create(ctx, service.CreateProjectInput{OrganizationID: "", Name: "P"})
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("create without an organization: error = %v, want ErrInvalidInput", err)
	}

	// Listing a missing organization is a 404, not an empty list, so an empty
	// result always means "none yet".
	if _, err := p.projects.ListByOrganization(ctx, "org-missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("list of a missing organization: error = %v, want ErrNotFound", err)
	}
}

func TestProjectServiceScopesNameUniquenessToTheOrganization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)

	first, err := p.organizations.Create(ctx, service.CreateOrganizationInput{Name: "first-org", Email: "a@example.com"})
	if err != nil {
		t.Fatalf("first organization: %v", err)
	}
	second, err := p.organizations.Create(ctx, service.CreateOrganizationInput{Name: "second-org", Email: "b@example.com"})
	if err != nil {
		t.Fatalf("second organization: %v", err)
	}

	if _, err := p.projects.Create(ctx, service.CreateProjectInput{OrganizationID: first.ID, Name: "Shared"}); err != nil {
		t.Fatalf("create in the first organization: %v", err)
	}
	// The same name in another organization is fine.
	if _, err := p.projects.Create(ctx, service.CreateProjectInput{OrganizationID: second.ID, Name: "Shared"}); err != nil {
		t.Fatalf("same name in another organization: %v", err)
	}
	// The same name in the same organization is not.
	if _, err := p.projects.Create(ctx, service.CreateProjectInput{
		OrganizationID: first.ID, Name: "shared",
	}); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate name: error = %v, want ErrAlreadyExists", err)
	}

	projects, err := p.projects.ListByOrganization(ctx, first.ID)
	if err != nil || len(projects) != 1 {
		t.Fatalf("list = %v, %v; want only the first organization's project", projects, err)
	}
}

func TestWorkspaceServiceDerivesItsOrganization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)
	org, project, workspace := p.seed(t)

	if workspace.OrganizationID != org.ID {
		t.Errorf("organizationID = %q, want the project's %q", workspace.OrganizationID, org.ID)
	}
	if workspace.ProjectID != project.ID {
		t.Errorf("projectID = %q, want %q", workspace.ProjectID, project.ID)
	}
	if !workspace.TracksLatestTerraform() {
		t.Errorf("terraformVersion = %q, want the latest default", workspace.TerraformVersion)
	}

	if _, err := p.workspaces.Create(ctx, service.CreateWorkspaceInput{
		ProjectID: "prj-missing", Name: "ws-one",
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("create in a missing project: error = %v, want ErrNotFound", err)
	}
	if _, err := p.workspaces.Create(ctx, service.CreateWorkspaceInput{
		ProjectID: project.ID, Name: "bad name",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("invalid name: error = %v, want ErrInvalidInput", err)
	}

	workspaces, err := p.workspaces.ListByProject(ctx, project.ID)
	if err != nil || len(workspaces) != 1 {
		t.Fatalf("list = %v, %v; want one workspace", workspaces, err)
	}
}

func TestRunServiceInheritsAutoApply(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)
	_, _, workspace := p.seed(t)

	run, err := p.runs.Create(ctx, service.CreateRunInput{
		WorkspaceID: workspace.ID, Message: "from CI", CreatedBy: "usr-1",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !run.AutoApply {
		t.Error("autoApply = false, want it inherited from the workspace")
	}
	if run.Status != domain.RunStatusPending {
		t.Errorf("status = %q, want pending", run.Status)
	}

	if _, err := p.runs.Create(ctx, service.CreateRunInput{
		WorkspaceID: "ws-missing", CreatedBy: "usr-1",
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("create in a missing workspace: error = %v, want ErrNotFound", err)
	}
	if _, err := p.runs.Create(ctx, service.CreateRunInput{
		WorkspaceID: workspace.ID, CreatedBy: "",
	}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("create without a creator: error = %v, want ErrInvalidInput", err)
	}
}

func TestRunServiceTransitionPersists(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)
	_, _, workspace := p.seed(t)

	run, err := p.runs.Create(ctx, service.CreateRunInput{WorkspaceID: workspace.ID, CreatedBy: "usr-1"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	moved, err := p.runs.Transition(ctx, run.ID, domain.RunStatusPlanning)
	if err != nil {
		t.Fatalf("transition: %v", err)
	}
	if moved.Status != domain.RunStatusPlanning {
		t.Errorf("status = %q, want planning", moved.Status)
	}

	// The change must survive a reload, not just the in-memory entity.
	reloaded, err := p.runs.Get(ctx, run.ID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Status != domain.RunStatusPlanning {
		t.Errorf("reloaded status = %q, want planning", reloaded.Status)
	}
	if !reloaded.UpdatedAt.After(reloaded.CreatedAt) {
		t.Errorf("updatedAt = %v, want it after createdAt %v", reloaded.UpdatedAt, reloaded.CreatedAt)
	}

	if _, err := p.runs.Transition(ctx, run.ID, domain.RunStatusApplied); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("illegal transition: error = %v, want ErrConflict", err)
	}
	if _, err := p.runs.Transition(ctx, "run-missing", domain.RunStatusPlanning); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("transition of a missing run: error = %v, want ErrNotFound", err)
	}

	// A refused transition must not have been persisted.
	after, err := p.runs.Get(ctx, run.ID)
	if err != nil || after.Status != domain.RunStatusPlanning {
		t.Errorf("status after a refused transition = %v (err %v), want planning", after.Status, err)
	}
}

func TestVariableSetService(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)
	org, _, _ := p.seed(t)

	set, err := p.variableSets.Create(ctx, service.CreateVariableSetInput{
		OrganizationID: org.ID,
		Name:           "Shared credentials",
		Global:         true,
		Variables: []service.VariableInput{
			{Key: "region", Value: "eu-west-1", Category: "terraform"},
			{Key: "AWS_SECRET_ACCESS_KEY", Value: "shhh", Category: "env", Sensitive: true},
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(set.Variables) != 2 || !set.HasSensitive() {
		t.Errorf("set = %+v, want two variables including a secret", set)
	}

	tests := []struct {
		name      string
		variables []service.VariableInput
		wantErr   error
	}{
		{
			name:      "unknown category",
			variables: []service.VariableInput{{Key: "region", Category: "secret"}},
			wantErr:   domain.ErrInvalidInput,
		},
		{
			name:      "hcl environment variable",
			variables: []service.VariableInput{{Key: "TAGS", Category: "env", HCL: true}},
			wantErr:   domain.ErrInvalidInput,
		},
		{
			name: "duplicate key in one category",
			variables: []service.VariableInput{
				{Key: "region", Category: "terraform"},
				{Key: "region", Category: "terraform"},
			},
			wantErr: domain.ErrAlreadyExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := p.variableSets.Create(ctx, service.CreateVariableSetInput{
				OrganizationID: org.ID, Name: "Another " + tt.name, Variables: tt.variables,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want it to wrap %v", err, tt.wantErr)
			}
		})
	}

	sets, err := p.variableSets.ListByOrganization(ctx, org.ID)
	if err != nil || len(sets) != 1 {
		t.Fatalf("list = %v, %v; want one set", sets, err)
	}
	if err := p.variableSets.Delete(ctx, set.ID); err != nil {
		t.Errorf("delete: %v", err)
	}
}

func TestModuleService(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)
	org, _, _ := p.seed(t)

	module, err := p.modules.Create(ctx, service.CreateModuleInput{
		OrganizationID: org.ID, Namespace: "acme", Name: "vpc", Provider: "aws",
		Versions: []string{"1.2.0"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if module.Source() != "acme/vpc/aws" {
		t.Errorf("source = %q, want acme/vpc/aws", module.Source())
	}

	// The registry triple is unique within the organization.
	if _, err := p.modules.Create(ctx, service.CreateModuleInput{
		OrganizationID: org.ID, Namespace: "acme", Name: "vpc", Provider: "aws",
	}); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate source: error = %v, want ErrAlreadyExists", err)
	}

	published, err := p.modules.PublishVersion(ctx, module.ID, "v1.10.0")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if latest, _ := published.LatestVersion(); latest != "1.10.0" {
		t.Errorf("latestVersion = %q, want 1.10.0", latest)
	}

	// The publication must be persisted, not only applied to the loaded entity.
	reloaded, err := p.modules.Get(ctx, module.ID)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(reloaded.Versions) != 2 {
		t.Errorf("versions = %v, want both releases persisted", reloaded.Versions)
	}

	if _, err := p.modules.PublishVersion(ctx, module.ID, "1.10.0"); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate version: error = %v, want ErrAlreadyExists", err)
	}
	if _, err := p.modules.PublishVersion(ctx, module.ID, "1.10"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("malformed version: error = %v, want ErrInvalidInput", err)
	}
	if _, err := p.modules.PublishVersion(ctx, "mod-missing", "1.0.0"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("publish to a missing module: error = %v, want ErrNotFound", err)
	}
}

func TestDeleteIsRefusedWhileDependentsRemain(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := newPlatform(t)
	org, project, workspace := p.seed(t)

	if _, err := p.runs.Create(ctx, service.CreateRunInput{
		WorkspaceID: workspace.ID, CreatedBy: "usr-1",
	}); err != nil {
		t.Fatalf("seed run: %v", err)
	}

	for _, tt := range []struct {
		name   string
		delete func() error
	}{
		{"organization with a project", func() error { return p.organizations.Delete(ctx, org.ID) }},
		{"project with a workspace", func() error { return p.projects.Delete(ctx, project.ID) }},
		{"workspace with a run", func() error { return p.workspaces.Delete(ctx, workspace.ID) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.delete(); !errors.Is(err, domain.ErrConflict) {
				t.Errorf("error = %v, want ErrConflict", err)
			}
		})
	}
}

// TestDependentCountFailuresPropagate uses a stub because a counting failure
// cannot be produced with a working adapter.
func TestDependentCountFailuresPropagate(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	countErr := errors.New("storage unavailable")

	repository := memory.NewOrganizationRepository()
	svc := service.NewOrganizationService(repository, []service.Dependents{{
		Label: "projects",
		Count: func(context.Context, string) (int, error) { return 0, countErr },
	}}, nil, nil)

	org, err := svc.Create(ctx, service.CreateOrganizationInput{Name: "acme-corp", Email: "ops@acme.com"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.Delete(ctx, org.ID); !errors.Is(err, countErr) {
		t.Errorf("error = %v, want it to wrap %v", err, countErr)
	}
}

// TestExistenceCheckFailuresPropagate covers the other injected collaborator.
func TestExistenceCheckFailuresPropagate(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	checkErr := errors.New("storage unavailable")

	svc := service.NewProjectService(memory.NewProjectRepository(),
		func(context.Context, string) (bool, error) { return false, checkErr },
		nil, nil, nil)

	_, err := svc.Create(ctx, service.CreateProjectInput{OrganizationID: "org-1", Name: "P"})
	if !errors.Is(err, checkErr) {
		t.Errorf("error = %v, want it to wrap %v", err, checkErr)
	}
}

// TestServicesUseTheInjectedClockAndIDs proves the optional collaborators are
// honoured, which is what makes the rest of these tests reproducible.
func TestServicesUseTheInjectedClockAndIDs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixed := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)
	svc := service.NewOrganizationService(memory.NewOrganizationRepository(), nil,
		func() string { return "org-fixed" },
		func() time.Time { return fixed })

	org, err := svc.Create(ctx, service.CreateOrganizationInput{Name: "acme-corp", Email: "ops@acme.com"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if org.ID != "org-fixed" {
		t.Errorf("id = %q, want the injected identifier", org.ID)
	}
	if !org.CreatedAt.Equal(fixed) {
		t.Errorf("createdAt = %v, want the injected clock %v", org.CreatedAt, fixed)
	}
}
