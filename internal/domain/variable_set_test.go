package domain_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/0xhackerspace/terraform-service/internal/domain"
)

func mustVariable(t *testing.T, key, value string, category domain.VariableCategory, sensitive, hcl bool) domain.Variable {
	t.Helper()

	variable, err := domain.NewVariable(key, value, category, sensitive, hcl)
	if err != nil {
		t.Fatalf("build variable %q: %v", key, err)
	}
	return variable
}

func TestNewVariable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		key       string
		category  domain.VariableCategory
		hcl       bool
		wantField string
	}{
		{name: "terraform variable", key: "region", category: domain.VariableCategoryTerraform},
		{name: "environment variable", key: "AWS_REGION", category: domain.VariableCategoryEnv},
		{name: "hcl terraform variable", key: "tags", category: domain.VariableCategoryTerraform, hcl: true},
		{name: "leading underscore is allowed", key: "_internal", category: domain.VariableCategoryEnv},
		{name: "empty key", key: "", category: domain.VariableCategoryTerraform, wantField: "key"},
		{name: "key starting with a digit", key: "1region", category: domain.VariableCategoryTerraform, wantField: "key"},
		{name: "key with a hyphen", key: "aws-region", category: domain.VariableCategoryTerraform, wantField: "key"},
		{name: "key too long", key: strings.Repeat("k", 129), category: domain.VariableCategoryTerraform, wantField: "key"},
		{name: "unknown category", key: "region", category: domain.VariableCategory("secret"), wantField: "category"},
		{name: "hcl environment variable", key: "TAGS", category: domain.VariableCategoryEnv, hcl: true, wantField: "hcl"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			variable, err := domain.NewVariable(tt.key, "value", tt.category, false, tt.hcl)

			if tt.wantField != "" {
				assertValidationError(t, err, tt.wantField)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if variable.Key != strings.TrimSpace(tt.key) {
				t.Errorf("key = %q, want %q", variable.Key, tt.key)
			}
		})
	}
}

// TestSensitiveVariableNeverRenders is the guard that matters: a secret must
// not reach a log or a formatted string by accident.
func TestSensitiveVariableNeverRenders(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-token"
	sensitive := mustVariable(t, "api_token", secret, domain.VariableCategoryTerraform, true, false)
	ordinary := mustVariable(t, "region", "eu-west-1", domain.VariableCategoryTerraform, false, false)

	t.Run("fmt verbs redact", func(t *testing.T) {
		t.Parallel()

		for _, format := range []string{"%v", "%s", "%+v"} {
			if got := fmt.Sprintf(format, sensitive); strings.Contains(got, secret) {
				t.Errorf("Sprintf(%q) = %q, want the value redacted", format, got)
			}
		}
		if got := sensitive.String(); !strings.Contains(got, "[REDACTED]") {
			t.Errorf("String() = %q, want it to mark the value as redacted", got)
		}
	})

	t.Run("slog redacts", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		slog.New(slog.NewJSONHandler(&buf, nil)).Info("variable", slog.Any("variable", sensitive))

		if strings.Contains(buf.String(), secret) {
			t.Errorf("log output = %s, want the value redacted", buf.String())
		}
		if !strings.Contains(buf.String(), "[REDACTED]") {
			t.Errorf("log output = %s, want a redaction marker", buf.String())
		}
		if !strings.Contains(buf.String(), "api_token") {
			t.Errorf("log output = %s, want the key to remain visible", buf.String())
		}
	})

	t.Run("an ordinary value is still visible", func(t *testing.T) {
		t.Parallel()

		if got := ordinary.String(); !strings.Contains(got, "eu-west-1") {
			t.Errorf("String() = %q, want the value shown", got)
		}

		var buf bytes.Buffer
		slog.New(slog.NewJSONHandler(&buf, nil)).Info("variable", slog.Any("variable", ordinary))
		if !strings.Contains(buf.String(), "eu-west-1") {
			t.Errorf("log output = %s, want the value shown", buf.String())
		}
	})

	t.Run("the value remains readable to an executor", func(t *testing.T) {
		t.Parallel()

		if sensitive.Value != secret {
			t.Errorf("Value = %q, want the secret readable via the field", sensitive.Value)
		}
	})
}

func validVariableSetParams(t *testing.T) domain.VariableSetParams {
	t.Helper()

	return domain.VariableSetParams{
		ID:             "varset-1",
		OrganizationID: "org-1",
		Name:           "Shared AWS credentials",
		Variables: []domain.Variable{
			mustVariable(t, "region", "eu-west-1", domain.VariableCategoryTerraform, false, false),
			mustVariable(t, "AWS_SECRET_ACCESS_KEY", "shhh", domain.VariableCategoryEnv, true, false),
		},
		CreatedAt: time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC),
	}
}

func TestNewVariableSet(t *testing.T) {
	t.Parallel()

	t.Run("valid set", func(t *testing.T) {
		t.Parallel()

		set, err := domain.NewVariableSet(validVariableSetParams(t))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(set.Variables) != 2 {
			t.Fatalf("len(variables) = %d, want 2", len(set.Variables))
		}
		if !set.HasSensitive() {
			t.Error("HasSensitive() = false, want true")
		}

		found, ok := set.Variable(domain.VariableCategoryTerraform, "region")
		if !ok || found.Value != "eu-west-1" {
			t.Errorf("Variable(terraform, region) = %+v, %v; want the stored variable", found, ok)
		}
		if _, ok := set.Variable(domain.VariableCategoryEnv, "region"); ok {
			t.Error("Variable(env, region) found a variable from another category")
		}
	})

	t.Run("the same key in two categories is allowed", func(t *testing.T) {
		t.Parallel()

		params := validVariableSetParams(t)
		params.Variables = []domain.Variable{
			mustVariable(t, "region", "eu-west-1", domain.VariableCategoryTerraform, false, false),
			mustVariable(t, "region", "eu-west-1", domain.VariableCategoryEnv, false, false),
		}
		if _, err := domain.NewVariableSet(params); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("a duplicate key in one category is rejected", func(t *testing.T) {
		t.Parallel()

		params := validVariableSetParams(t)
		params.Variables = []domain.Variable{
			mustVariable(t, "region", "eu-west-1", domain.VariableCategoryTerraform, false, false),
			mustVariable(t, "region", "us-east-1", domain.VariableCategoryTerraform, false, false),
		}
		_, err := domain.NewVariableSet(params)
		if !errors.Is(err, domain.ErrAlreadyExists) {
			t.Fatalf("error = %v, want it to wrap ErrAlreadyExists", err)
		}
	})

	t.Run("an invalid variable is rejected", func(t *testing.T) {
		t.Parallel()

		params := validVariableSetParams(t)
		// Built as a zero value, bypassing NewVariable.
		params.Variables = []domain.Variable{{Key: "bad key", Category: domain.VariableCategoryTerraform}}

		_, err := domain.NewVariableSet(params)
		assertValidationError(t, err, "key")
	})

	t.Run("an empty set is valid", func(t *testing.T) {
		t.Parallel()

		params := validVariableSetParams(t)
		params.Variables = nil

		set, err := domain.NewVariableSet(params)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if set.HasSensitive() {
			t.Error("HasSensitive() = true, want false for an empty set")
		}
		if set.Variables == nil {
			t.Error("Variables = nil, want an empty slice")
		}
	})

	t.Run("the variables slice is copied", func(t *testing.T) {
		t.Parallel()

		params := validVariableSetParams(t)
		set, err := domain.NewVariableSet(params)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		params.Variables[0].Value = "mutated"

		stored, _ := set.Variable(domain.VariableCategoryTerraform, "region")
		if stored.Value != "eu-west-1" {
			t.Errorf("value = %q, want the entity to hold its own copy", stored.Value)
		}
	})

	t.Run("required fields", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name      string
			mutate    func(p *domain.VariableSetParams)
			wantField string
		}{
			{"missing id", func(p *domain.VariableSetParams) { p.ID = "" }, "id"},
			{"missing organization", func(p *domain.VariableSetParams) { p.OrganizationID = "" }, "organization_id"},
			{"empty name", func(p *domain.VariableSetParams) { p.Name = "  " }, "name"},
			{"zero creation time", func(p *domain.VariableSetParams) { p.CreatedAt = time.Time{} }, "created_at"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()

				params := validVariableSetParams(t)
				tt.mutate(&params)

				_, err := domain.NewVariableSet(params)
				assertValidationError(t, err, tt.wantField)
			})
		}
	})
}

// TestSensitiveVariableGoSyntaxIsNotRedacted documents a real limitation rather
// than asserting a guarantee the type cannot make: fmt's %#v prints the
// Go-syntax representation and ignores Stringer, so it exposes the value.
func TestSensitiveVariableGoSyntaxIsNotRedacted(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-token"
	sensitive := mustVariable(t, "api_token", secret, domain.VariableCategoryTerraform, true, false)

	if got := fmt.Sprintf("%#v", sensitive); !strings.Contains(got, secret) {
		t.Skipf("%%#v no longer exposes the value (%s); the documented limitation may be gone", got)
	}
}
