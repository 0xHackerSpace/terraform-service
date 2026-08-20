package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

func validModuleParams() domain.ModuleParams {
	return domain.ModuleParams{
		ID:             "mod-1",
		OrganizationID: "org-1",
		Namespace:      "acme",
		Name:           "vpc",
		Provider:       "aws",
		Versions:       []string{"1.0.0"},
		CreatedAt:      time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC),
	}
}

func TestNewModule(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		mutate    func(p *domain.ModuleParams)
		wantField string
		assert    func(t *testing.T, m *domain.Module)
	}{
		{
			name:   "valid module",
			mutate: func(*domain.ModuleParams) {},
			assert: func(t *testing.T, m *domain.Module) {
				if m.Source() != "acme/vpc/aws" {
					t.Errorf("Source() = %q, want %q", m.Source(), "acme/vpc/aws")
				}
			},
		},
		{
			name: "a module without versions is valid",
			mutate: func(p *domain.ModuleParams) {
				p.Versions = nil
			},
			assert: func(t *testing.T, m *domain.Module) {
				if version, ok := m.LatestVersion(); ok {
					t.Errorf("LatestVersion() = %q, true; want no version", version)
				}
			},
		},
		{
			name: "underscores and hyphens are allowed in a name",
			mutate: func(p *domain.ModuleParams) {
				p.Name = "vpc-network_base"
			},
			assert: func(t *testing.T, m *domain.Module) {
				if m.Name != "vpc-network_base" {
					t.Errorf("name = %q, want it preserved", m.Name)
				}
			},
		},
		{
			name: "versions are stored ordered",
			mutate: func(p *domain.ModuleParams) {
				p.Versions = []string{"1.10.0", "v1.2.0", "1.2.10", "0.9.0"}
			},
			assert: func(t *testing.T, m *domain.Module) {
				want := []string{"0.9.0", "1.2.0", "1.2.10", "1.10.0"}
				if len(m.Versions) != len(want) {
					t.Fatalf("versions = %v, want %v", m.Versions, want)
				}
				for i, version := range want {
					if m.Versions[i] != version {
						t.Errorf("versions[%d] = %q, want %q", i, m.Versions[i], version)
					}
				}
				// 1.10.0 must beat 1.2.10: ordering is numeric, not lexical.
				if latest, _ := m.LatestVersion(); latest != "1.10.0" {
					t.Errorf("LatestVersion() = %q, want %q", latest, "1.10.0")
				}
			},
		},
		{name: "missing id", mutate: func(p *domain.ModuleParams) { p.ID = "" }, wantField: "id"},
		{
			name:      "missing organization",
			mutate:    func(p *domain.ModuleParams) { p.OrganizationID = "" },
			wantField: "organization_id",
		},
		{
			name:      "uppercase namespace",
			mutate:    func(p *domain.ModuleParams) { p.Namespace = "ACME" },
			wantField: "namespace",
		},
		{
			name:      "name with a trailing hyphen",
			mutate:    func(p *domain.ModuleParams) { p.Name = "vpc-" },
			wantField: "name",
		},
		{
			name:      "name with a slash would break the source",
			mutate:    func(p *domain.ModuleParams) { p.Name = "vpc/aws" },
			wantField: "name",
		},
		{
			name:      "empty provider",
			mutate:    func(p *domain.ModuleParams) { p.Provider = "" },
			wantField: "provider",
		},
		{
			name:      "provider too long",
			mutate:    func(p *domain.ModuleParams) { p.Provider = strings.Repeat("a", 65) },
			wantField: "provider",
		},
		{
			name:      "malformed version",
			mutate:    func(p *domain.ModuleParams) { p.Versions = []string{"1.0"} },
			wantField: "version",
		},
		{
			name:      "zero creation time",
			mutate:    func(p *domain.ModuleParams) { p.CreatedAt = time.Time{} },
			wantField: "created_at",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			params := validModuleParams()
			tt.mutate(&params)

			module, err := domain.NewModule(params)

			if tt.wantField != "" {
				assertValidationError(t, err, tt.wantField)
				if module != nil {
					t.Errorf("module = %+v, want nil on error", module)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tt.assert(t, module)
		})
	}
}

func TestNewModuleRejectsDuplicateVersions(t *testing.T) {
	t.Parallel()

	params := validModuleParams()
	params.Versions = []string{"1.0.0", "v1.0.0"}

	_, err := domain.NewModule(params)
	if !errors.Is(err, domain.ErrAlreadyExists) {
		t.Fatalf("error = %v, want it to wrap ErrAlreadyExists", err)
	}
}

func TestModuleAddVersion(t *testing.T) {
	t.Parallel()

	module, err := domain.NewModule(validModuleParams())
	if err != nil {
		t.Fatalf("build module: %v", err)
	}

	if err := module.AddVersion("1.1.0"); err != nil {
		t.Fatalf("add version: %v", err)
	}
	if latest, ok := module.LatestVersion(); !ok || latest != "1.1.0" {
		t.Errorf("LatestVersion() = %q, %v; want 1.1.0, true", latest, ok)
	}

	// An older release published late must not become the latest.
	if err := module.AddVersion("v0.5.0"); err != nil {
		t.Fatalf("add older version: %v", err)
	}
	if latest, _ := module.LatestVersion(); latest != "1.1.0" {
		t.Errorf("LatestVersion() = %q, want 1.1.0", latest)
	}

	if err := module.AddVersion("1.1.0"); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("error = %v, want it to wrap ErrAlreadyExists", err)
	}
	if err := module.AddVersion("not-a-version"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("error = %v, want it to wrap ErrInvalidInput", err)
	}
}

func TestModuleHasVersion(t *testing.T) {
	t.Parallel()

	module, err := domain.NewModule(validModuleParams())
	if err != nil {
		t.Fatalf("build module: %v", err)
	}

	tests := []struct {
		version string
		want    bool
	}{
		{"1.0.0", true},
		{"v1.0.0", true},  // normalised before comparison
		{" 1.0.0 ", true}, // trimmed
		{"1.0.1", false},
		{"garbage", false}, // an unparseable version is simply absent
	}

	for _, tt := range tests {
		if got := module.HasVersion(tt.version); got != tt.want {
			t.Errorf("HasVersion(%q) = %v, want %v", tt.version, got, tt.want)
		}
	}
}
