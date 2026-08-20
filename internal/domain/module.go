package domain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	maxModuleNameLength     = 64
	maxModuleProviderLength = 64
)

// modulePartPattern matches the registry's naming rules: lowercase alphanumeric
// segments joined by single hyphens or underscores.
var modulePartPattern = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

// Module is a private registry entry. Its identity is the triple
// namespace/name/provider, which is how a configuration refers to it:
//
//	module "vpc" {
//	  source  = "acme/vpc/aws"
//	  version = "1.4.0"
//	}
type Module struct {
	ID             string
	OrganizationID string
	Namespace      string
	Name           string
	Provider       string
	Description    string
	// Versions are published releases, kept sorted oldest first.
	Versions  []string
	CreatedAt time.Time
}

// ModuleParams carries the input of NewModule.
type ModuleParams struct {
	ID             string
	OrganizationID string
	Namespace      string
	Name           string
	Provider       string
	Description    string
	Versions       []string
	CreatedAt      time.Time
}

// NewModule builds a valid Module or reports why the input is unacceptable.
//
// Invariants: ID and OrganizationID are well-formed; Namespace, Name and
// Provider follow the registry's lowercase naming rules, because they form the
// module source; every version is a release of the form major.minor.patch, and
// versions are unique; CreatedAt is set.
//
// A module with no versions is valid: the registry entry exists before its
// first release is published.
func NewModule(params ModuleParams) (*Module, error) {
	id, err := validateID("id", params.ID)
	if err != nil {
		return nil, err
	}
	organizationID, err := validateID("organization_id", params.OrganizationID)
	if err != nil {
		return nil, err
	}
	namespace, err := validateModulePart("namespace", params.Namespace, maxModuleNameLength)
	if err != nil {
		return nil, err
	}
	name, err := validateModulePart("name", params.Name, maxModuleNameLength)
	if err != nil {
		return nil, err
	}
	provider, err := validateModulePart("provider", params.Provider, maxModuleProviderLength)
	if err != nil {
		return nil, err
	}
	description, err := validateOptionalText("description", params.Description, maxDescriptionLength)
	if err != nil {
		return nil, err
	}
	if params.CreatedAt.IsZero() {
		return nil, newValidationError("created_at", "must not be zero")
	}

	module := &Module{
		ID:             id,
		OrganizationID: organizationID,
		Namespace:      namespace,
		Name:           name,
		Provider:       provider,
		Description:    description,
		Versions:       make([]string, 0, len(params.Versions)),
		CreatedAt:      params.CreatedAt.UTC(),
	}

	// AddVersion performs the validation, uniqueness check and ordering, so
	// the constructor and later publications cannot disagree.
	for _, raw := range params.Versions {
		if err := module.AddVersion(raw); err != nil {
			return nil, err
		}
	}
	return module, nil
}

// Source is the module address a configuration uses: namespace/name/provider.
func (m Module) Source() string {
	return strings.Join([]string{m.Namespace, m.Name, m.Provider}, "/")
}

// AddVersion publishes a release, keeping Versions sorted oldest first. It
// returns an error wrapping ErrAlreadyExists when the version is already
// published.
func (m *Module) AddVersion(raw string) error {
	normalised, err := validateVersion("version", raw)
	if err != nil {
		return err
	}
	for _, existing := range m.Versions {
		if existing == normalised {
			return fmt.Errorf("module version %q: %w", normalised, ErrAlreadyExists)
		}
	}

	m.Versions = append(m.Versions, normalised)
	sort.Slice(m.Versions, func(i, j int) bool {
		left, _ := parseVersion(m.Versions[i])
		right, _ := parseVersion(m.Versions[j])
		return left.less(right)
	})
	return nil
}

// LatestVersion returns the newest published release, and false when the module
// has no releases yet.
func (m Module) LatestVersion() (string, bool) {
	if len(m.Versions) == 0 {
		return "", false
	}
	return m.Versions[len(m.Versions)-1], true
}

// HasVersion reports whether a release is published. The argument is normalised
// first, so "v1.2.3" and "1.2.3" are the same release.
func (m Module) HasVersion(raw string) bool {
	normalised, err := validateVersion("version", raw)
	if err != nil {
		return false
	}
	for _, existing := range m.Versions {
		if existing == normalised {
			return true
		}
	}
	return false
}

func validateModulePart(field, value string, max int) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", newValidationError(field, "must not be empty")
	}
	if len(value) > max {
		return "", newValidationError(field, fmt.Sprintf("must not exceed %d characters", max))
	}
	if !modulePartPattern.MatchString(value) {
		return "", newValidationError(field,
			"must be lowercase alphanumeric segments separated by single hyphens or underscores")
	}
	return value, nil
}
