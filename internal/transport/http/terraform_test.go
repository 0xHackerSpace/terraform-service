package http_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/app"
	"github.com/0xhackerspace/terraform-service/internal/config"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// client drives the fully wired application over its own routes. These tests
// are deliberately integration-shaped: the entity graph only holds together
// when routing, handlers, use cases and adapters agree, and that is exactly
// where the interesting defects live.
type client struct {
	t   *testing.T
	app *fiber.App
}

func newClient(t *testing.T) *client {
	t.Helper()

	cfg := config.Config{
		Environment: config.EnvDevelopment,
		HTTP:        testConfig(),
		Log:         config.LogConfig{Level: "error", Format: "json"},
	}
	application, err := app.New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("build application: %v", err)
	}
	return &client{t: t, app: application.Server()}
}

func (c *client) do(method, path, body string) (*http.Response, map[string]any) {
	c.t.Helper()

	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	}

	res, err := c.app.Test(req, -1)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	c.t.Cleanup(func() { _ = res.Body.Close() })

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatalf("read body: %v", err)
	}
	var decoded map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			c.t.Fatalf("%s %s: decode %s: %v", method, path, raw, err)
		}
	}
	return res, decoded
}

// created performs a request that must succeed and returns the entity's id.
func (c *client) created(method, path, body string, wantStatus int) (map[string]any, string) {
	c.t.Helper()

	res, decoded := c.do(method, path, body)
	if res.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: status = %d, want %d (body %v)", method, path, res.StatusCode, wantStatus, decoded)
	}
	id, _ := decoded["id"].(string)
	return decoded, id
}

// fixture builds an organization → project → workspace chain, the spine every
// other entity hangs off.
type fixture struct {
	client                 *client
	orgID, projectID, wsID string
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	c := newClient(t)
	_, orgID := c.created(http.MethodPost, "/api/v1/organizations",
		`{"name":"acme-corp","email":"ops@acme.com"}`, http.StatusCreated)
	_, projectID := c.created(http.MethodPost, "/api/v1/organizations/"+orgID+"/projects",
		`{"name":"Platform Infra","description":"shared networking"}`, http.StatusCreated)
	_, wsID := c.created(http.MethodPost, "/api/v1/projects/"+projectID+"/workspaces",
		`{"name":"production-network","terraform_version":"v1.9.5","auto_apply":true,"working_directory":"./infra/prod"}`,
		http.StatusCreated)

	return fixture{client: c, orgID: orgID, projectID: projectID, wsID: wsID}
}

// TestPathParametersSurviveLaterRequests guards a real defect. Fiber returns
// strings that point into fasthttp's recycled request buffer, so an
// organization ID read from the path and stored on a project was overwritten by
// a later request's bytes — the project came back owned by an organization that
// never existed. The server sets Immutable so those strings are copies.
//
// The test only fails when a *subsequent* request reuses the buffer, which is
// why it re-reads the entities at the end rather than right after creating them.
func TestPathParametersSurviveLaterRequests(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	// Traffic that recycles the buffers the ids were read from.
	for i := 0; i < 5; i++ {
		f.client.do(http.MethodGet, "/api/v1/organizations/"+f.orgID+"/projects", "")
		f.client.do(http.MethodGet, "/api/v1/projects/"+f.projectID+"/workspaces", "")
		f.client.do(http.MethodGet, "/health", "")
	}

	_, project := f.client.do(http.MethodGet, "/api/v1/projects/"+f.projectID, "")
	if got := project["organization_id"]; got != f.orgID {
		t.Errorf("project organization_id = %v, want %v: a stored path parameter was corrupted", got, f.orgID)
	}

	_, workspace := f.client.do(http.MethodGet, "/api/v1/workspaces/"+f.wsID, "")
	if got := workspace["project_id"]; got != f.projectID {
		t.Errorf("workspace project_id = %v, want %v", got, f.projectID)
	}
	if got := workspace["organization_id"]; got != f.orgID {
		t.Errorf("workspace organization_id = %v, want %v", got, f.orgID)
	}
}

func TestOrganizationEndpoints(t *testing.T) {
	t.Parallel()

	c := newClient(t)

	org, orgID := c.created(http.MethodPost, "/api/v1/organizations",
		`{"name":"acme-corp","email":"OPS@Acme.com"}`, http.StatusCreated)
	if org["email"] != "ops@acme.com" {
		t.Errorf("email = %v, want it normalised to lowercase", org["email"])
	}

	res, _ := c.do(http.MethodGet, "/api/v1/organizations/"+orgID, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("get: status = %d, want 200", res.StatusCode)
	}

	_, list := c.do(http.MethodGet, "/api/v1/organizations", "")
	if items, ok := list["organizations"].([]any); !ok || len(items) != 1 {
		t.Fatalf("list = %v, want exactly one organization", list)
	}

	// The name is unique, case-insensitively.
	res, body := c.do(http.MethodPost, "/api/v1/organizations", `{"name":"ACME-CORP","email":"other@acme.com"}`)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate name: status = %d, want 409 (body %v)", res.StatusCode, body)
	}

	res, _ = c.do(http.MethodDelete, "/api/v1/organizations/"+orgID, "")
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want 204", res.StatusCode)
	}
	res, _ = c.do(http.MethodGet, "/api/v1/organizations/"+orgID, "")
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete: status = %d, want 404", res.StatusCode)
	}
}

// TestChildRequiresAnExistingParent covers the referential integrity the domain
// deliberately leaves to the use case layer.
func TestChildRequiresAnExistingParent(t *testing.T) {
	t.Parallel()

	c := newClient(t)

	tests := []struct {
		name string
		path string
		body string
	}{
		{"project under a missing organization", "/api/v1/organizations/org-missing/projects", `{"name":"P"}`},
		{"workspace in a missing project", "/api/v1/projects/prj-missing/workspaces", `{"name":"ws-one"}`},
		{"run in a missing workspace", "/api/v1/workspaces/ws-missing/runs", `{"created_by":"usr-1"}`},
		{"variable set under a missing organization", "/api/v1/organizations/org-missing/variable-sets", `{"name":"Creds"}`},
		{"module under a missing organization", "/api/v1/organizations/org-missing/modules", `{"namespace":"acme","name":"vpc","provider":"aws"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			res, body := c.do(http.MethodPost, tt.path, tt.body)
			if res.StatusCode != http.StatusNotFound {
				t.Fatalf("status = %d, want 404 (body %v)", res.StatusCode, body)
			}
		})
	}
}

// TestDeleteIsRefusedWhileChildrenRemain covers the other half: a parent must
// not be able to orphan its children.
func TestDeleteIsRefusedWhileChildrenRemain(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.client

	for _, tt := range []struct {
		name string
		path string
	}{
		{"organization with a project", "/api/v1/organizations/" + f.orgID},
		{"project with a workspace", "/api/v1/projects/" + f.projectID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, body := c.do(http.MethodDelete, tt.path, "")
			if res.StatusCode != http.StatusConflict {
				t.Fatalf("status = %d, want 409 (body %v)", res.StatusCode, body)
			}
			if code := errorCode(t, body); code != response.CodeConflict {
				t.Errorf("code = %q, want %q", code, response.CodeConflict)
			}
		})
	}

	// A workspace with a run is refused too; emptying the chain then succeeds.
	c.created(http.MethodPost, "/api/v1/workspaces/"+f.wsID+"/runs", `{"created_by":"usr-1"}`, http.StatusCreated)
	if res, _ := c.do(http.MethodDelete, "/api/v1/workspaces/"+f.wsID, ""); res.StatusCode != http.StatusConflict {
		t.Fatalf("workspace with a run: status = %d, want 409", res.StatusCode)
	}
}

func TestDeleteSucceedsOnceChildrenAreGone(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.client

	for _, path := range []string{
		"/api/v1/workspaces/" + f.wsID,
		"/api/v1/projects/" + f.projectID,
		"/api/v1/organizations/" + f.orgID,
	} {
		res, body := c.do(http.MethodDelete, path, "")
		if res.StatusCode != http.StatusNoContent {
			t.Fatalf("DELETE %s: status = %d, want 204 (body %v)", path, res.StatusCode, body)
		}
	}
}

func TestWorkspaceInheritsItsOrganization(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	_, workspace := f.client.do(http.MethodGet, "/api/v1/workspaces/"+f.wsID, "")
	if got := workspace["organization_id"]; got != f.orgID {
		t.Errorf("organization_id = %v, want the project's organization %v", got, f.orgID)
	}
	if got := workspace["terraform_version"]; got != "1.9.5" {
		t.Errorf("terraform_version = %v, want the v prefix normalised away", got)
	}
	if got := workspace["working_directory"]; got != "infra/prod" {
		t.Errorf("working_directory = %v, want it cleaned", got)
	}
	if got := workspace["execution_mode"]; got != "remote" {
		t.Errorf("execution_mode = %v, want the remote default", got)
	}
}

func TestRunLifecycleOverHTTP(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.client

	run, runID := c.created(http.MethodPost, "/api/v1/workspaces/"+f.wsID+"/runs",
		`{"message":"from CI","created_by":"usr-1"}`, http.StatusCreated)

	if run["status"] != "pending" {
		t.Errorf("status = %v, want pending", run["status"])
	}
	// auto_apply is inherited from the workspace, not supplied by the caller.
	if run["auto_apply"] != true {
		t.Errorf("auto_apply = %v, want it inherited from the workspace", run["auto_apply"])
	}

	for _, status := range []string{"planning", "planned", "applying", "applied"} {
		res, body := c.do(http.MethodPost, "/api/v1/runs/"+runID+"/transition",
			`{"status":"`+status+`"}`)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("transition to %s: status = %d (body %v)", status, res.StatusCode, body)
		}
		if body["status"] != status {
			t.Errorf("status = %v, want %v", body["status"], status)
		}
	}

	// An applied run is terminal.
	res, body := c.do(http.MethodPost, "/api/v1/runs/"+runID+"/transition", `{"status":"planning"}`)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("transition from a terminal status: status = %d, want 409 (body %v)", res.StatusCode, body)
	}
	if code := errorCode(t, body); code != response.CodeConflict {
		t.Errorf("code = %q, want %q", code, response.CodeConflict)
	}

	// An unknown status is bad input, not a conflict.
	res, body = c.do(http.MethodPost, "/api/v1/runs/"+runID+"/transition", `{"status":"teleporting"}`)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown status: status = %d, want 400 (body %v)", res.StatusCode, body)
	}

	_, list := c.do(http.MethodGet, "/api/v1/workspaces/"+f.wsID+"/runs", "")
	if runs, ok := list["runs"].([]any); !ok || len(runs) != 1 {
		t.Fatalf("list = %v, want exactly one run", list)
	}
}

// TestSensitiveVariableIsNeverReturned is the transport half of the redaction
// rule: a secret is write-only over the API.
func TestSensitiveVariableIsNeverReturned(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.client

	const secret = "super-secret-token"
	body := `{"name":"Shared AWS credentials","global":true,"variables":[
		{"key":"region","value":"eu-west-1","category":"terraform"},
		{"key":"AWS_SECRET_ACCESS_KEY","value":"` + secret + `","category":"env","sensitive":true}
	]}`

	created, setID := c.created(http.MethodPost, "/api/v1/organizations/"+f.orgID+"/variable-sets",
		body, http.StatusCreated)

	assertNoSecret := func(label string, payload map[string]any) {
		t.Helper()

		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if strings.Contains(string(raw), secret) {
			t.Errorf("%s leaked the sensitive value: %s", label, raw)
		}
		if !strings.Contains(string(raw), "eu-west-1") {
			t.Errorf("%s dropped a non-sensitive value: %s", label, raw)
		}
		if !strings.Contains(string(raw), "AWS_SECRET_ACCESS_KEY") {
			t.Errorf("%s dropped the sensitive variable's key: %s", label, raw)
		}
	}

	assertNoSecret("create response", created)

	_, fetched := c.do(http.MethodGet, "/api/v1/variable-sets/"+setID, "")
	assertNoSecret("get response", fetched)

	_, listed := c.do(http.MethodGet, "/api/v1/organizations/"+f.orgID+"/variable-sets", "")
	assertNoSecret("list response", listed)
}

func TestModuleRegistryEndpoints(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.client

	module, moduleID := c.created(http.MethodPost, "/api/v1/organizations/"+f.orgID+"/modules",
		`{"namespace":"acme","name":"vpc","provider":"aws","versions":["1.2.0"]}`, http.StatusCreated)

	if module["source"] != "acme/vpc/aws" {
		t.Errorf("source = %v, want acme/vpc/aws", module["source"])
	}
	if module["latest_version"] != "1.2.0" {
		t.Errorf("latest_version = %v, want 1.2.0", module["latest_version"])
	}

	// Publishing orders numerically, not lexically.
	published, _ := c.created(http.MethodPost, "/api/v1/modules/"+moduleID+"/versions",
		`{"version":"v1.10.0"}`, http.StatusCreated)
	if published["latest_version"] != "1.10.0" {
		t.Errorf("latest_version = %v, want 1.10.0", published["latest_version"])
	}

	res, body := c.do(http.MethodPost, "/api/v1/modules/"+moduleID+"/versions", `{"version":"1.10.0"}`)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate version: status = %d, want 409 (body %v)", res.StatusCode, body)
	}
	if code := errorCode(t, body); code != response.CodeAlreadyExists {
		t.Errorf("code = %q, want %q", code, response.CodeAlreadyExists)
	}

	res, body = c.do(http.MethodPost, "/api/v1/modules/"+moduleID+"/versions", `{"version":"1.10"}`)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed version: status = %d, want 400 (body %v)", res.StatusCode, body)
	}

	// A module has no children, so it deletes freely.
	if res, _ := c.do(http.MethodDelete, "/api/v1/modules/"+moduleID, ""); res.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want 204", res.StatusCode)
	}
}

func TestCollectionsSerialiseAsArrays(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	for _, tt := range []struct {
		path string
		key  string
	}{
		{"/api/v1/organizations/" + f.orgID + "/variable-sets", "variable_sets"},
		{"/api/v1/organizations/" + f.orgID + "/modules", "modules"},
		{"/api/v1/workspaces/" + f.wsID + "/runs", "runs"},
	} {
		_, body := f.client.do(http.MethodGet, tt.path, "")
		items, ok := body[tt.key].([]any)
		if !ok {
			t.Errorf("GET %s: %q = %v, want an empty array rather than null", tt.path, tt.key, body[tt.key])
			continue
		}
		if len(items) != 0 {
			t.Errorf("GET %s: %q = %v, want it empty", tt.path, tt.key, items)
		}
	}
}

func TestMalformedBodyIsRejectedConsistently(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	for _, path := range []string{
		"/api/v1/organizations",
		"/api/v1/organizations/" + f.orgID + "/projects",
		"/api/v1/projects/" + f.projectID + "/workspaces",
		"/api/v1/workspaces/" + f.wsID + "/runs",
		"/api/v1/organizations/" + f.orgID + "/variable-sets",
		"/api/v1/organizations/" + f.orgID + "/modules",
	} {
		res, body := f.client.do(http.MethodPost, path, `{"name":`)
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s: status = %d, want 400", path, res.StatusCode)
			continue
		}
		if code := errorCode(t, body); code != response.CodeInvalidInput {
			t.Errorf("POST %s: code = %q, want %q", path, code, response.CodeInvalidInput)
		}
	}
}

// errorCode extracts the code from the standard error envelope.
func errorCode(t *testing.T, body map[string]any) string {
	t.Helper()

	envelope, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("body = %v, want an error envelope", body)
	}
	code, _ := envelope["code"].(string)
	return code
}
