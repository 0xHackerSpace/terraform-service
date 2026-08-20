package handler

import "github.com/0xhackerspace/terraform-service/internal/domain"

// Route parameter names, shared by the router and the handlers so a rename
// cannot silently break a lookup.
const (
	paramOrganizationID = "organization_id"
	paramProjectID      = "project_id"
	paramWorkspaceID    = "workspace_id"
	paramRunID          = "run_id"
	paramVariableSetID  = "variable_set_id"
	paramModuleID       = "module_id"
	paramUserID         = "id"
)

// errInvalidBody is returned when a request body is not the JSON object the
// endpoint expects. The parser's own message is internal detail.
var errInvalidBody = &domain.ValidationError{
	Field:   "body",
	Message: "must be a valid JSON object",
}
