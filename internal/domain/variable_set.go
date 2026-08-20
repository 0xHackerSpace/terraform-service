package domain

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"
)

// VariableCategory says how a variable reaches Terraform.
type VariableCategory string

const (
	// VariableCategoryTerraform is passed as an input variable to the
	// configuration.
	VariableCategoryTerraform VariableCategory = "terraform"
	// VariableCategoryEnv is exported into the environment of the run.
	VariableCategoryEnv VariableCategory = "env"
)

// Valid reports whether the category is one the platform understands.
func (c VariableCategory) Valid() bool {
	switch c {
	case VariableCategoryTerraform, VariableCategoryEnv:
		return true
	default:
		return false
	}
}

func (c VariableCategory) String() string { return string(c) }

// redacted is what a sensitive value renders as. It is a fixed string so a
// redacted value never hints at the length of the secret.
const redacted = "[REDACTED]"

const maxVariableKeyLength = 128

// variableKeyPattern matches an identifier Terraform and the shell both accept.
var variableKeyPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// Variable is a single key/value pair supplied to a run.
//
// A sensitive Variable renders as [REDACTED] through fmt's %v, %s and %+v and
// through log/slog, so a secret cannot be leaked by an incidental format verb
// or a structured log attribute.
//
// Two paths still expose the value, both of them explicit and greppable:
// reading the Value field, which is what an executor needs, and fmt's %#v,
// which prints the Go-syntax representation and by design ignores Stringer.
// Neither can be closed without making the value unreadable to its legitimate
// consumer; the sensitive flag is a guard against accident, not against a
// caller who means it.
type Variable struct {
	Key       string
	Value     string
	Category  VariableCategory
	Sensitive bool
	// HCL parses Value as an HCL expression rather than a literal string.
	HCL bool
}

// NewVariable builds a valid Variable or reports why the input is
// unacceptable.
//
// Invariants: Key is a Terraform/shell-safe identifier; Category is known;
// only a terraform variable may be marked HCL, because an environment variable
// is always a plain string.
func NewVariable(key, value string, category VariableCategory, sensitive, hcl bool) (Variable, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Variable{}, newValidationError("key", "must not be empty")
	}
	if len(key) > maxVariableKeyLength {
		return Variable{}, newValidationError("key",
			fmt.Sprintf("must not exceed %d characters", maxVariableKeyLength))
	}
	if !variableKeyPattern.MatchString(key) {
		return Variable{}, newValidationError("key",
			"must start with a letter or underscore and contain only letters, digits and underscores")
	}
	if !category.Valid() {
		return Variable{}, newValidationError("category", "must be one of terraform, env")
	}
	if hcl && category != VariableCategoryTerraform {
		return Variable{}, newValidationError("hcl", "is only valid for a terraform variable")
	}

	return Variable{Key: key, Value: value, Category: category, Sensitive: sensitive, HCL: hcl}, nil
}

// String renders the variable, redacting a sensitive value. It satisfies
// fmt.Stringer, so %v and %s are safe.
func (v Variable) String() string {
	return fmt.Sprintf("%s=%s", v.Key, v.displayValue())
}

// LogValue renders the variable for log/slog, redacting a sensitive value. It
// satisfies slog.LogValuer, so passing a Variable as a log attribute is safe.
//
// This is the domain's only use of log/slog, and it does not log: it implements
// a standard-library interface so that leaking a secret requires deliberately
// reading Value.
func (v Variable) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("key", v.Key),
		slog.String("value", v.displayValue()),
		slog.String("category", v.Category.String()),
		slog.Bool("sensitive", v.Sensitive),
	)
}

func (v Variable) displayValue() string {
	if v.Sensitive {
		return redacted
	}
	return v.Value
}

// VariableSet is a reusable collection of variables owned by an organization.
// A global set applies to every workspace in the organization; a non-global set
// applies where it is explicitly attached.
type VariableSet struct {
	ID             string
	OrganizationID string
	Name           string
	Description    string
	Global         bool
	Variables      []Variable
	CreatedAt      time.Time
}

// VariableSetParams carries the input of NewVariableSet.
type VariableSetParams struct {
	ID             string
	OrganizationID string
	Name           string
	Description    string
	Global         bool
	Variables      []Variable
	CreatedAt      time.Time
}

// NewVariableSet builds a valid VariableSet or reports why the input is
// unacceptable.
//
// Invariants: ID and OrganizationID are well-formed; Name is a non-empty
// display name; a key is unique within a category, so a terraform variable and
// an environment variable may share a name; every variable is itself valid;
// CreatedAt is set.
//
// The Variables slice is copied, so a caller mutating its own slice afterwards
// cannot reach inside the entity.
func NewVariableSet(params VariableSetParams) (*VariableSet, error) {
	id, err := validateID("id", params.ID)
	if err != nil {
		return nil, err
	}
	organizationID, err := validateID("organization_id", params.OrganizationID)
	if err != nil {
		return nil, err
	}
	name, err := validateDisplayName("name", params.Name)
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

	variables := make([]Variable, 0, len(params.Variables))
	seen := make(map[string]struct{}, len(params.Variables))
	for _, variable := range params.Variables {
		// Re-validate rather than trust: a Variable can be built as a zero
		// value without passing through NewVariable.
		validated, err := NewVariable(variable.Key, variable.Value, variable.Category,
			variable.Sensitive, variable.HCL)
		if err != nil {
			return nil, err
		}

		key := validated.Category.String() + ":" + validated.Key
		if _, duplicate := seen[key]; duplicate {
			return nil, fmt.Errorf("variable %q in category %s: %w",
				validated.Key, validated.Category, ErrAlreadyExists)
		}
		seen[key] = struct{}{}
		variables = append(variables, validated)
	}

	return &VariableSet{
		ID:             id,
		OrganizationID: organizationID,
		Name:           name,
		Description:    description,
		Global:         params.Global,
		Variables:      variables,
		CreatedAt:      params.CreatedAt.UTC(),
	}, nil
}

// Variable returns the variable stored under the given category and key.
func (s VariableSet) Variable(category VariableCategory, key string) (Variable, bool) {
	for _, variable := range s.Variables {
		if variable.Category == category && variable.Key == key {
			return variable, true
		}
	}
	return Variable{}, false
}

// HasSensitive reports whether the set carries at least one secret, which
// callers use to decide how the set may be displayed or exported.
func (s VariableSet) HasSensitive() bool {
	for _, variable := range s.Variables {
		if variable.Sensitive {
			return true
		}
	}
	return false
}
