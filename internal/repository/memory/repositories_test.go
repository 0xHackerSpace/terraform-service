package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/repository/memory"
)

// Each repository configures the shared store differently — a scoped unique
// key, a parent filter, a deep copy. Those choices are what these tests cover;
// the mechanics they rest on are in store_test.go.

func TestProjectRepositoryScopesUniquenessToTheOrganization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewProjectRepository()

	project := func(id, orgID, name string) *domain.Project {
		t.Helper()
		built, err := domain.NewProject(id, orgID, name, "", storeTime)
		if err != nil {
			t.Fatalf("build project %q: %v", id, err)
		}
		return built
	}

	if err := repository.Create(ctx, project("prj-1", "org-1", "Shared")); err != nil {
		t.Fatalf("create: %v", err)
	}
	// The same name under a different organization is allowed.
	if err := repository.Create(ctx, project("prj-2", "org-2", "Shared")); err != nil {
		t.Fatalf("same name in another organization: %v", err)
	}
	// The same name under the same organization is not, case-insensitively.
	if err := repository.Create(ctx, project("prj-3", "org-1", "shared")); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate name: error = %v, want ErrAlreadyExists", err)
	}

	projects, err := repository.ListByOrganization(ctx, "org-1")
	if err != nil || len(projects) != 1 || projects[0].ID != "prj-1" {
		t.Fatalf("list = %v, %v; want only org-1's project", projects, err)
	}

	count, err := repository.CountByOrganization(ctx, "org-1")
	if err != nil || count != 1 {
		t.Errorf("count = %d, %v; want 1", count, err)
	}
	if count, _ := repository.CountByOrganization(ctx, "org-missing"); count != 0 {
		t.Errorf("count of a missing organization = %d, want 0", count)
	}
}

// TestWorkspaceRepositoryScopesUniquenessToTheOrganization records a rule that
// is easy to get wrong: a workspace name is unique across the organization, not
// merely within its project. That is why the entity carries both IDs.
func TestWorkspaceRepositoryScopesUniquenessToTheOrganization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewWorkspaceRepository()

	workspace := func(id, orgID, projectID, name string) *domain.Workspace {
		t.Helper()
		built, err := domain.NewWorkspace(domain.WorkspaceParams{
			ID: id, OrganizationID: orgID, ProjectID: projectID, Name: name, CreatedAt: storeTime,
		})
		if err != nil {
			t.Fatalf("build workspace %q: %v", id, err)
		}
		return built
	}

	if err := repository.Create(ctx, workspace("ws-1", "org-1", "prj-1", "production")); err != nil {
		t.Fatalf("create: %v", err)
	}
	// A different project in the same organization does not free the name.
	if err := repository.Create(ctx, workspace("ws-2", "org-1", "prj-2", "production")); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("same name in another project of the same organization: error = %v, want ErrAlreadyExists", err)
	}
	// A different organization does.
	if err := repository.Create(ctx, workspace("ws-3", "org-2", "prj-3", "production")); err != nil {
		t.Errorf("same name in another organization: %v", err)
	}

	workspaces, err := repository.ListByProject(ctx, "prj-1")
	if err != nil || len(workspaces) != 1 {
		t.Fatalf("list = %v, %v; want one workspace", workspaces, err)
	}
	if count, _ := repository.CountByProject(ctx, "prj-1"); count != 1 {
		t.Errorf("count = %d, want 1", count)
	}
}

func TestRunRepositoryAllowsManyRunsAndPersistsUpdates(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewRunRepository()

	run := func(id string, offset time.Duration) *domain.Run {
		t.Helper()
		built, err := domain.NewRun(domain.RunParams{
			ID: id, WorkspaceID: "ws-1", CreatedBy: "usr-1", CreatedAt: storeTime.Add(offset),
		})
		if err != nil {
			t.Fatalf("build run %q: %v", id, err)
		}
		return built
	}

	// A workspace may have any number of runs: there is no unique key.
	for i, id := range []string{"run-1", "run-2", "run-3"} {
		if err := repository.Create(ctx, run(id, time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}

	runs, err := repository.ListByWorkspace(ctx, "ws-1")
	if err != nil || len(runs) != 3 {
		t.Fatalf("list = %v, %v; want three runs", runs, err)
	}
	if count, _ := repository.CountByWorkspace(ctx, "ws-1"); count != 3 {
		t.Errorf("count = %d, want 3", count)
	}
	if count, _ := repository.CountByWorkspace(ctx, "ws-other"); count != 0 {
		t.Errorf("count of another workspace = %d, want 0", count)
	}

	stored := run("run-1", 0)
	if err := stored.TransitionTo(domain.RunStatusPlanning, storeTime.Add(time.Hour)); err != nil {
		t.Fatalf("transition: %v", err)
	}
	if err := repository.Update(ctx, stored); err != nil {
		t.Fatalf("update: %v", err)
	}
	reloaded, err := repository.FindByID(ctx, "run-1")
	if err != nil || reloaded.Status != domain.RunStatusPlanning {
		t.Errorf("reloaded = %v, %v; want the planning status persisted", reloaded, err)
	}

	if err := repository.Update(ctx, run("run-missing", 0)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update missing: error = %v, want ErrNotFound", err)
	}
	if err := repository.Update(ctx, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("update nil: error = %v, want ErrInvalidInput", err)
	}
}

// TestVariableSetRepositoryStoresADeepCopy matters because a VariableSet owns a
// slice: a plain value copy would share its backing array with the caller.
func TestVariableSetRepositoryStoresADeepCopy(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewVariableSetRepository()

	variable, err := domain.NewVariable("region", "eu-west-1", domain.VariableCategoryTerraform, false, false)
	if err != nil {
		t.Fatalf("build variable: %v", err)
	}
	set, err := domain.NewVariableSet(domain.VariableSetParams{
		ID: "varset-1", OrganizationID: "org-1", Name: "Shared",
		Variables: []domain.Variable{variable}, CreatedAt: storeTime,
	})
	if err != nil {
		t.Fatalf("build set: %v", err)
	}
	if err := repository.Create(ctx, set); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Mutating the caller's entity must not reach the stored one.
	set.Variables[0].Value = "mutated"

	stored, err := repository.FindByID(ctx, "varset-1")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Variables[0].Value != "eu-west-1" {
		t.Errorf("value = %q, want the repository to hold its own copy", stored.Variables[0].Value)
	}

	// And mutating what was read back must not reach it either.
	stored.Variables[0].Value = "mutated again"
	again, err := repository.FindByID(ctx, "varset-1")
	if err != nil {
		t.Fatalf("find again: %v", err)
	}
	if again.Variables[0].Value != "eu-west-1" {
		t.Errorf("value = %q, want reads to return copies", again.Variables[0].Value)
	}
}

// TestModuleRepositoryStoresADeepCopy is the same rule for the version slice.
func TestModuleRepositoryStoresADeepCopy(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewModuleRepository()

	module, err := domain.NewModule(domain.ModuleParams{
		ID: "mod-1", OrganizationID: "org-1", Namespace: "acme", Name: "vpc", Provider: "aws",
		Versions: []string{"1.0.0"}, CreatedAt: storeTime,
	})
	if err != nil {
		t.Fatalf("build module: %v", err)
	}
	if err := repository.Create(ctx, module); err != nil {
		t.Fatalf("create: %v", err)
	}

	module.Versions[0] = "9.9.9"

	stored, err := repository.FindByID(ctx, "mod-1")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored.Versions[0] != "1.0.0" {
		t.Errorf("version = %q, want the repository to hold its own copy", stored.Versions[0])
	}

	// The registry triple is the unique key, scoped by organization.
	duplicate, err := domain.NewModule(domain.ModuleParams{
		ID: "mod-2", OrganizationID: "org-1", Namespace: "acme", Name: "vpc", Provider: "aws",
		CreatedAt: storeTime,
	})
	if err != nil {
		t.Fatalf("build duplicate: %v", err)
	}
	if err := repository.Create(ctx, duplicate); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate source: error = %v, want ErrAlreadyExists", err)
	}

	otherOrg, err := domain.NewModule(domain.ModuleParams{
		ID: "mod-3", OrganizationID: "org-2", Namespace: "acme", Name: "vpc", Provider: "aws",
		CreatedAt: storeTime,
	})
	if err != nil {
		t.Fatalf("build other organization's module: %v", err)
	}
	if err := repository.Create(ctx, otherOrg); err != nil {
		t.Errorf("same source in another organization: %v", err)
	}

	// Publishing a version goes through Update.
	stored.Versions = append(stored.Versions, "1.1.0")
	if err := repository.Update(ctx, stored); err != nil {
		t.Fatalf("update: %v", err)
	}
	reloaded, err := repository.FindByID(ctx, "mod-1")
	if err != nil || len(reloaded.Versions) != 2 {
		t.Errorf("reloaded versions = %v (err %v), want both persisted", reloaded.Versions, err)
	}
}

func TestVariableSetRepositoryFiltersByOrganization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewVariableSetRepository()

	for _, seed := range []struct{ id, orgID, name string }{
		{"varset-1", "org-1", "First"},
		{"varset-2", "org-1", "Second"},
		{"varset-3", "org-2", "Third"},
	} {
		set, err := domain.NewVariableSet(domain.VariableSetParams{
			ID: seed.id, OrganizationID: seed.orgID, Name: seed.name, CreatedAt: storeTime,
		})
		if err != nil {
			t.Fatalf("build %s: %v", seed.id, err)
		}
		if err := repository.Create(ctx, set); err != nil {
			t.Fatalf("create %s: %v", seed.id, err)
		}
	}

	sets, err := repository.ListByOrganization(ctx, "org-1")
	if err != nil || len(sets) != 2 {
		t.Fatalf("list = %v, %v; want two sets", sets, err)
	}
	count, err := repository.CountByOrganization(ctx, "org-1")
	if err != nil || count != 2 {
		t.Errorf("count = %d, %v; want 2", count, err)
	}
}

// TestUpdateRefusesARename records that the store deliberately does not
// re-index a changed unique key: it fails loudly instead of corrupting the
// index. Whoever adds a rename use case will meet this test.
func TestUpdateRefusesARename(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repository := memory.NewModuleRepository()

	module, err := domain.NewModule(domain.ModuleParams{
		ID: "mod-1", OrganizationID: "org-1", Namespace: "acme", Name: "vpc", Provider: "aws",
		CreatedAt: storeTime,
	})
	if err != nil {
		t.Fatalf("build module: %v", err)
	}
	if err := repository.Create(ctx, module); err != nil {
		t.Fatalf("create: %v", err)
	}

	renamed, err := domain.NewModule(domain.ModuleParams{
		ID: "mod-1", OrganizationID: "org-1", Namespace: "acme", Name: "network", Provider: "aws",
		CreatedAt: storeTime,
	})
	if err != nil {
		t.Fatalf("build renamed module: %v", err)
	}
	if err := repository.Update(ctx, renamed); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("rename: error = %v, want ErrConflict", err)
	}

	// The original must be untouched.
	stored, err := repository.FindByID(ctx, "mod-1")
	if err != nil || stored.Name != "vpc" {
		t.Errorf("stored = %v (err %v), want the original name", stored, err)
	}
}

// TestEveryRepositoryGuardsItsInputs checks that each adapter wires the nil
// check and the context check, rather than trusting that one of them does.
func TestEveryRepositoryGuardsItsInputs(t *testing.T) {
	t.Parallel()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name       string
		createNil  func(ctx context.Context) error
		createReal func(ctx context.Context) error
	}{
		{
			name:      "organization",
			createNil: func(ctx context.Context) error { return memory.NewOrganizationRepository().Create(ctx, nil) },
			createReal: func(ctx context.Context) error {
				return memory.NewOrganizationRepository().Create(ctx, newOrganization(t, "org-1", "acme-corp", storeTime))
			},
		},
		{
			name:      "project",
			createNil: func(ctx context.Context) error { return memory.NewProjectRepository().Create(ctx, nil) },
			createReal: func(ctx context.Context) error {
				project, err := domain.NewProject("prj-1", "org-1", "P", "", storeTime)
				if err != nil {
					return err
				}
				return memory.NewProjectRepository().Create(ctx, project)
			},
		},
		{
			name:      "workspace",
			createNil: func(ctx context.Context) error { return memory.NewWorkspaceRepository().Create(ctx, nil) },
			createReal: func(ctx context.Context) error {
				workspace, err := domain.NewWorkspace(domain.WorkspaceParams{
					ID: "ws-1", OrganizationID: "org-1", ProjectID: "prj-1", Name: "production", CreatedAt: storeTime,
				})
				if err != nil {
					return err
				}
				return memory.NewWorkspaceRepository().Create(ctx, workspace)
			},
		},
		{
			name:      "run",
			createNil: func(ctx context.Context) error { return memory.NewRunRepository().Create(ctx, nil) },
			createReal: func(ctx context.Context) error {
				run, err := domain.NewRun(domain.RunParams{
					ID: "run-1", WorkspaceID: "ws-1", CreatedBy: "usr-1", CreatedAt: storeTime,
				})
				if err != nil {
					return err
				}
				return memory.NewRunRepository().Create(ctx, run)
			},
		},
		{
			name:      "variable set",
			createNil: func(ctx context.Context) error { return memory.NewVariableSetRepository().Create(ctx, nil) },
			createReal: func(ctx context.Context) error {
				set, err := domain.NewVariableSet(domain.VariableSetParams{
					ID: "varset-1", OrganizationID: "org-1", Name: "Shared", CreatedAt: storeTime,
				})
				if err != nil {
					return err
				}
				return memory.NewVariableSetRepository().Create(ctx, set)
			},
		},
		{
			name:      "module",
			createNil: func(ctx context.Context) error { return memory.NewModuleRepository().Create(ctx, nil) },
			createReal: func(ctx context.Context) error {
				module, err := domain.NewModule(domain.ModuleParams{
					ID: "mod-1", OrganizationID: "org-1", Namespace: "acme", Name: "vpc",
					Provider: "aws", CreatedAt: storeTime,
				})
				if err != nil {
					return err
				}
				return memory.NewModuleRepository().Create(ctx, module)
			},
		},
		{
			name:      "user",
			createNil: func(ctx context.Context) error { return memory.NewUserRepository().Create(ctx, nil) },
			createReal: func(ctx context.Context) error {
				user, err := domain.NewUser("usr-1", "Ada", "ada@example.com", storeTime)
				if err != nil {
					return err
				}
				return memory.NewUserRepository().Create(ctx, user)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.createNil(context.Background()); !errors.Is(err, domain.ErrInvalidInput) {
				t.Errorf("create nil: error = %v, want ErrInvalidInput", err)
			}
			if err := tt.createReal(cancelled); !errors.Is(err, context.Canceled) {
				t.Errorf("create with a cancelled context: error = %v, want context.Canceled", err)
			}
		})
	}
}
