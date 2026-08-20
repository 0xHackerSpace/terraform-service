package domain

import (
	"path"
	"strings"
	"time"
)

// ExecutionMode says where a workspace's Terraform operations run.
type ExecutionMode string

const (
	// ExecutionModeRemote runs operations on the platform's own workers.
	ExecutionModeRemote ExecutionMode = "remote"
	// ExecutionModeLocal runs operations on the caller's machine; the platform
	// only stores state.
	ExecutionModeLocal ExecutionMode = "local"
	// ExecutionModeAgent runs operations on a self-hosted agent.
	ExecutionModeAgent ExecutionMode = "agent"
)

// Valid reports whether the mode is one the platform understands.
func (m ExecutionMode) Valid() bool {
	switch m {
	case ExecutionModeRemote, ExecutionModeLocal, ExecutionModeAgent:
		return true
	default:
		return false
	}
}

func (m ExecutionMode) String() string { return string(m) }

// Workspace is where Terraform state lives and runs are executed. It belongs to
// a project, and through it to an organization.
type Workspace struct {
	ID             string
	OrganizationID string
	ProjectID      string
	Name           string
	Description    string
	// TerraformVersion is a concrete release such as "1.9.5", or
	// LatestVersionConstraint to track the newest available.
	TerraformVersion string
	ExecutionMode    ExecutionMode
	// AutoApply applies a successful plan without waiting for confirmation.
	AutoApply bool
	// WorkingDirectory is the path within the configuration that Terraform runs
	// from. Empty means the repository root.
	WorkingDirectory string
	CreatedAt        time.Time
}

// WorkspaceParams carries the input of NewWorkspace. A struct is used instead
// of positional arguments because the entity has more fields than a call site
// can keep straight.
type WorkspaceParams struct {
	ID               string
	OrganizationID   string
	ProjectID        string
	Name             string
	Description      string
	TerraformVersion string
	ExecutionMode    ExecutionMode
	AutoApply        bool
	WorkingDirectory string
	CreatedAt        time.Time
}

// NewWorkspace builds a valid Workspace or reports why the input is
// unacceptable.
//
// Invariants: ID, OrganizationID and ProjectID are well-formed; Name is an
// addressable identifier, since it appears in API paths; TerraformVersion is a
// concrete release or "latest", defaulting to "latest" when omitted;
// ExecutionMode is known, defaulting to remote; WorkingDirectory is a relative
// path that cannot escape the configuration root; CreatedAt is set.
func NewWorkspace(params WorkspaceParams) (*Workspace, error) {
	id, err := validateID("id", params.ID)
	if err != nil {
		return nil, err
	}
	organizationID, err := validateID("organization_id", params.OrganizationID)
	if err != nil {
		return nil, err
	}
	projectID, err := validateID("project_id", params.ProjectID)
	if err != nil {
		return nil, err
	}
	name, err := validateIdentifier("name", params.Name)
	if err != nil {
		return nil, err
	}
	description, err := validateOptionalText("description", params.Description, maxDescriptionLength)
	if err != nil {
		return nil, err
	}

	terraformVersion, err := normaliseTerraformVersion(params.TerraformVersion)
	if err != nil {
		return nil, err
	}

	executionMode := params.ExecutionMode
	if executionMode == "" {
		executionMode = ExecutionModeRemote
	}
	if !executionMode.Valid() {
		return nil, newValidationError("execution_mode", "must be one of remote, local, agent")
	}

	workingDirectory, err := validateWorkingDirectory(params.WorkingDirectory)
	if err != nil {
		return nil, err
	}

	if params.CreatedAt.IsZero() {
		return nil, newValidationError("created_at", "must not be zero")
	}

	return &Workspace{
		ID:               id,
		OrganizationID:   organizationID,
		ProjectID:        projectID,
		Name:             name,
		Description:      description,
		TerraformVersion: terraformVersion,
		ExecutionMode:    executionMode,
		AutoApply:        params.AutoApply,
		WorkingDirectory: workingDirectory,
		CreatedAt:        params.CreatedAt.UTC(),
	}, nil
}

// TracksLatestTerraform reports whether the workspace follows the newest
// Terraform release rather than a pinned one.
func (w Workspace) TracksLatestTerraform() bool {
	return w.TerraformVersion == LatestVersionConstraint
}

func normaliseTerraformVersion(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, LatestVersionConstraint) {
		return LatestVersionConstraint, nil
	}
	return validateVersion("terraform_version", raw)
}

// validateWorkingDirectory keeps the path inside the configuration: it must be
// relative and must not traverse upwards. The check is on the cleaned path, so
// "a/../../b" is rejected rather than silently normalised.
func validateWorkingDirectory(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len(raw) > maxPathLength {
		return "", newValidationError("working_directory", "must not exceed 255 characters")
	}
	if err := rejectUnprintable("working_directory", raw); err != nil {
		return "", err
	}
	if strings.HasPrefix(raw, "/") {
		return "", newValidationError("working_directory", "must be a relative path")
	}
	if strings.ContainsRune(raw, '\\') {
		return "", newValidationError("working_directory", "must use forward slashes")
	}

	cleaned := path.Clean(raw)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", newValidationError("working_directory", "must not traverse outside the configuration root")
	}
	if cleaned == "." {
		return "", nil
	}
	return cleaned, nil
}
