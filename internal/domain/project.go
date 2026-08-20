package domain

import "time"

// Project groups workspaces inside an organization. It is the unit teams
// organise their infrastructure around, and the level at which access is
// expected to be granted once authorization exists.
type Project struct {
	ID             string
	OrganizationID string
	Name           string
	Description    string
	CreatedAt      time.Time
}

// NewProject builds a valid Project or reports why the input is unacceptable.
//
// Invariants: ID and OrganizationID are well-formed; Name is a non-empty
// display name — projects are not addressed by name, so spaces are allowed;
// Description is optional; CreatedAt is set.
func NewProject(id, organizationID, name, description string, createdAt time.Time) (*Project, error) {
	id, err := validateID("id", id)
	if err != nil {
		return nil, err
	}
	organizationID, err = validateID("organization_id", organizationID)
	if err != nil {
		return nil, err
	}
	name, err = validateDisplayName("name", name)
	if err != nil {
		return nil, err
	}
	description, err = validateOptionalText("description", description, maxDescriptionLength)
	if err != nil {
		return nil, err
	}
	if createdAt.IsZero() {
		return nil, newValidationError("created_at", "must not be zero")
	}

	return &Project{
		ID:             id,
		OrganizationID: organizationID,
		Name:           name,
		Description:    description,
		CreatedAt:      createdAt.UTC(),
	}, nil
}
