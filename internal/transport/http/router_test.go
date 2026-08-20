package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/0xhackerspace/terraform-service/internal/config"
	"github.com/0xhackerspace/terraform-service/internal/domain"
	"github.com/0xhackerspace/terraform-service/internal/repository/memory"
	"github.com/0xhackerspace/terraform-service/internal/service"
	transporthttp "github.com/0xhackerspace/terraform-service/internal/transport/http"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/handler"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/middleware"
	"github.com/0xhackerspace/terraform-service/internal/transport/http/response"
)

// stubUseCases substitutes the service at the handler boundary so transport
// behaviour can be tested independently of the application logic.
type stubUseCases struct {
	createFn func(ctx context.Context, in service.CreateUserInput) (*domain.User, error)
	getFn    func(ctx context.Context, id string) (*domain.User, error)
	listFn   func(ctx context.Context) ([]domain.User, error)
	deleteFn func(ctx context.Context, id string) error
}

func (s stubUseCases) Create(ctx context.Context, in service.CreateUserInput) (*domain.User, error) {
	return s.createFn(ctx, in)
}
func (s stubUseCases) Get(ctx context.Context, id string) (*domain.User, error) {
	return s.getFn(ctx, id)
}
func (s stubUseCases) List(ctx context.Context) ([]domain.User, error) { return s.listFn(ctx) }
func (s stubUseCases) Delete(ctx context.Context, id string) error     { return s.deleteFn(ctx, id) }

func testConfig() config.HTTPConfig {
	return config.HTTPConfig{
		Host:            "127.0.0.1",
		Port:            8080,
		ReadTimeout:     time.Second,
		WriteTimeout:    time.Second,
		IdleTimeout:     time.Second,
		ShutdownTimeout: time.Second,
		BodyLimit:       1 << 20,
	}
}

// discardLogger keeps the test output readable while exercising the real
// middleware chain.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func newTestServer(t *testing.T, users handler.UserUseCases, checks ...handler.ReadinessCheck) *fiber.App {
	t.Helper()

	return transporthttp.NewServer(testConfig(), discardLogger(), transporthttp.Handlers{
		Health: handler.NewHealthHandler(checks...),
		User:   handler.NewUserHandler(users),
	})
}

func newTestServerWithRealService(t *testing.T) *fiber.App {
	t.Helper()

	svc := service.NewUserService(memory.NewUserRepository(), nil, nil)
	return newTestServer(t, svc)
}

func doRequest(t *testing.T, app *fiber.App, req *http.Request) *http.Response {
	t.Helper()

	// -1 disables the test timeout; the handlers under test never block.
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func jsonRequest(t *testing.T, method, target, body string) *http.Request {
	t.Helper()

	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return req
}

func decode[T any](t *testing.T, res *http.Response) T {
	t.Helper()

	var out T
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return out
}

func TestHealthEndpoint(t *testing.T) {
	t.Parallel()

	app := newTestServerWithRealService(t)
	res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/health", nil))

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	body := decode[map[string]string](t, res)
	if body["status"] != "ok" {
		t.Errorf(`status = %q, want "ok"`, body["status"])
	}
}

func TestReadyEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		checks     []handler.ReadinessCheck
		wantStatus int
		wantBody   string
	}{
		{
			name:       "ready with no registered checks",
			wantStatus: http.StatusOK,
			wantBody:   "ok",
		},
		{
			name: "ready when every check passes",
			checks: []handler.ReadinessCheck{
				{Name: "database", Check: func(context.Context) error { return nil }},
			},
			wantStatus: http.StatusOK,
			wantBody:   "ok",
		},
		{
			name: "unavailable when a check fails",
			checks: []handler.ReadinessCheck{
				{Name: "database", Check: func(context.Context) error { return errors.New("connection refused") }},
			},
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestServer(t, service.NewUserService(memory.NewUserRepository(), nil, nil), tt.checks...)
			res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/ready", nil))

			if res.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.wantStatus)
			}
			body := decode[map[string]any](t, res)
			if body["status"] != tt.wantBody {
				t.Errorf("status = %v, want %q", body["status"], tt.wantBody)
			}
			// A failing check must not leak the underlying cause.
			if raw, err := json.Marshal(body); err == nil && strings.Contains(string(raw), "connection refused") {
				t.Error("readiness response leaked the internal error")
			}
		})
	}
}

func TestCreateUser(t *testing.T) {
	t.Parallel()

	app := newTestServerWithRealService(t)
	res := doRequest(t, app, jsonRequest(t, http.MethodPost, "/api/v1/users",
		`{"name":"Ada Lovelace","email":"ada@example.com"}`))

	if res.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusCreated)
	}
	body := decode[handler.UserResponse](t, res)
	if body.ID == "" {
		t.Error("id must be present in the response")
	}
	if body.Name != "Ada Lovelace" || body.Email != "ada@example.com" {
		t.Errorf("body = %+v, want the submitted name and email", body)
	}
	if body.CreatedAt.IsZero() {
		t.Error("created_at must be present in the response")
	}
}

func TestCreateUserValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		body      string
		wantCode  string
		wantField string
	}{
		{
			name:      "malformed JSON",
			body:      `{"name":`,
			wantCode:  "INVALID_INPUT",
			wantField: "body",
		},
		{
			name:      "missing name",
			body:      `{"email":"ada@example.com"}`,
			wantCode:  "INVALID_INPUT",
			wantField: "name",
		},
		{
			name:      "invalid email",
			body:      `{"name":"Ada","email":"nope"}`,
			wantCode:  "INVALID_INPUT",
			wantField: "email",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestServerWithRealService(t)
			res := doRequest(t, app, jsonRequest(t, http.MethodPost, "/api/v1/users", tt.body))

			if res.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusBadRequest)
			}
			body := decode[response.ErrorResponse](t, res)
			if body.Error.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, tt.wantCode)
			}
			if _, ok := body.Error.Details[tt.wantField]; !ok {
				t.Errorf("details = %v, want an entry for %q", body.Error.Details, tt.wantField)
			}
			if body.Error.RequestID == "" {
				t.Error("request_id must be present in the error envelope")
			}
		})
	}
}

func TestCreateUserConflict(t *testing.T) {
	t.Parallel()

	app := newTestServerWithRealService(t)
	body := `{"name":"Ada","email":"ada@example.com"}`

	if res := doRequest(t, app, jsonRequest(t, http.MethodPost, "/api/v1/users", body)); res.StatusCode != http.StatusCreated {
		t.Fatalf("first create: status = %d, want %d", res.StatusCode, http.StatusCreated)
	}

	res := doRequest(t, app, jsonRequest(t, http.MethodPost, "/api/v1/users", body))
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusConflict)
	}
	if got := decode[response.ErrorResponse](t, res).Error.Code; got != "ALREADY_EXISTS" {
		t.Errorf("code = %q, want %q", got, "ALREADY_EXISTS")
	}
}

func TestGetUserLifecycle(t *testing.T) {
	t.Parallel()

	app := newTestServerWithRealService(t)

	created := decode[handler.UserResponse](t, doRequest(t, app,
		jsonRequest(t, http.MethodPost, "/api/v1/users", `{"name":"Ada","email":"ada@example.com"}`)))

	res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/users/"+created.ID, nil))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("get: status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	if got := decode[handler.UserResponse](t, res).ID; got != created.ID {
		t.Errorf("id = %q, want %q", got, created.ID)
	}

	list := decode[handler.ListUsersResponse](t, doRequest(t, app,
		httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)))
	if len(list.Users) != 1 {
		t.Fatalf("len(users) = %d, want 1", len(list.Users))
	}

	del := doRequest(t, app, httptest.NewRequest(http.MethodDelete, "/api/v1/users/"+created.ID, nil))
	if del.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want %d", del.StatusCode, http.StatusNoContent)
	}

	missing := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/users/"+created.ID, nil))
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete: status = %d, want %d", missing.StatusCode, http.StatusNotFound)
	}
	if got := decode[response.ErrorResponse](t, missing).Error.Code; got != "NOT_FOUND" {
		t.Errorf("code = %q, want %q", got, "NOT_FOUND")
	}
}

func TestListUsersReturnsEmptyArray(t *testing.T) {
	t.Parallel()

	app := newTestServerWithRealService(t)
	res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	// An empty collection must serialise as [], never as null.
	if !strings.Contains(string(raw), `"users":[]`) {
		t.Errorf("body = %s, want an empty users array", raw)
	}
}

func TestErrorMapping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"not found", domain.ErrNotFound, http.StatusNotFound, "NOT_FOUND"},
		{"wrapped not found", fmt.Errorf("get user: %w", domain.ErrNotFound), http.StatusNotFound, "NOT_FOUND"},
		{"already exists", domain.ErrAlreadyExists, http.StatusConflict, "ALREADY_EXISTS"},
		{"invalid input", domain.ErrInvalidInput, http.StatusBadRequest, "INVALID_INPUT"},
		{"validation error", &domain.ValidationError{Field: "email", Message: "bad"}, http.StatusBadRequest, "INVALID_INPUT"},
		{"unknown error", errors.New("boom: secret connection string"), http.StatusInternalServerError, "INTERNAL_ERROR"},
		{"fiber error", fiber.NewError(http.StatusTeapot, "teapot"), http.StatusTeapot, "BAD_REQUEST"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestServer(t, stubUseCases{
				listFn: func(context.Context) ([]domain.User, error) { return nil, tt.err },
			})
			res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))

			if res.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.wantStatus)
			}

			raw, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			var body response.ErrorResponse
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if body.Error.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, tt.wantCode)
			}
			if body.Error.Message == "" {
				t.Error("message must not be empty")
			}
			if body.Error.RequestID == "" {
				t.Error("request_id must be present")
			}
			if strings.Contains(string(raw), "secret connection string") {
				t.Errorf("body = %s, want no internal detail leaked", raw)
			}
		})
	}
}

func TestUnknownRouteReturnsErrorEnvelope(t *testing.T) {
	t.Parallel()

	app := newTestServerWithRealService(t)
	res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil))

	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusNotFound)
	}
	if got := decode[response.ErrorResponse](t, res).Error.Code; got != "NOT_FOUND" {
		t.Errorf("code = %q, want %q", got, "NOT_FOUND")
	}
}

func TestRecoveryMiddlewareTurnsPanicIntoInternalError(t *testing.T) {
	t.Parallel()

	app := newTestServer(t, stubUseCases{
		listFn: func(context.Context) ([]domain.User, error) { panic("sensitive internal state") },
	})
	res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))

	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusInternalServerError)
	}
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if strings.Contains(string(raw), "sensitive internal state") {
		t.Errorf("body = %s, want no panic detail leaked", raw)
	}
	if !strings.Contains(string(raw), "INTERNAL_ERROR") {
		t.Errorf("body = %s, want the INTERNAL_ERROR code", raw)
	}
}

func TestRequestIDMiddleware(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		inbound  string
		wantEcho bool
	}{
		{name: "generates an id when absent", inbound: "", wantEcho: false},
		{name: "reuses a well-formed inbound id", inbound: "trace-abc_123.4", wantEcho: true},
		{name: "rejects an id with unsafe characters", inbound: "bad id\r\nInjected: 1", wantEcho: false},
		{name: "rejects an oversized id", inbound: strings.Repeat("a", 65), wantEcho: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestServerWithRealService(t)
			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			if tt.inbound != "" {
				// Set the raw value directly: the transport must not trust it.
				req.Header[middleware.HeaderRequestID] = []string{tt.inbound}
			}
			res := doRequest(t, app, req)

			got := res.Header.Get(middleware.HeaderRequestID)
			if got == "" {
				t.Fatal("response must carry a request id header")
			}
			if tt.wantEcho && got != tt.inbound {
				t.Errorf("request id = %q, want the inbound %q", got, tt.inbound)
			}
			if !tt.wantEcho && got == tt.inbound {
				t.Errorf("request id = %q, want a freshly generated id", got)
			}
		})
	}
}

func TestSecureHeaders(t *testing.T) {
	t.Parallel()

	app := newTestServerWithRealService(t)
	res := doRequest(t, app, httptest.NewRequest(http.MethodGet, "/health", nil))

	for header, want := range map[string]string{
		fiber.HeaderXContentTypeOptions: "nosniff",
		fiber.HeaderXFrameOptions:       "DENY",
		fiber.HeaderReferrerPolicy:      "no-referrer",
	} {
		if got := res.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if got := res.Header.Get(fiber.HeaderServer); got != "" {
		t.Errorf("Server header = %q, want it to be unset", got)
	}
}

func TestRequestContextReachesTheService(t *testing.T) {
	t.Parallel()

	received := make(chan context.Context, 1)
	app := newTestServer(t, stubUseCases{
		listFn: func(ctx context.Context) ([]domain.User, error) {
			received <- ctx
			return nil, nil
		},
	})

	doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))

	select {
	case ctx := <-received:
		if ctx == nil {
			t.Fatal("the service must receive a non-nil context")
		}
		if err := ctx.Err(); err != nil {
			t.Errorf("context error = %v, want a live context", err)
		}
	default:
		t.Fatal("the use case was never invoked")
	}
}

func TestBodyLimitIsEnforced(t *testing.T) {
	t.Parallel()

	cfg := testConfig()
	cfg.BodyLimit = 64

	app := transporthttp.NewServer(cfg, discardLogger(), transporthttp.Handlers{
		Health: handler.NewHealthHandler(),
		User:   handler.NewUserHandler(service.NewUserService(memory.NewUserRepository(), nil, nil)),
	})

	// The limit is enforced while the request is being read, so it is observed
	// over a real loopback listener rather than through app.Test. No external
	// service is involved.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go func() { _ = app.Listener(listener) }()
	t.Cleanup(func() { _ = app.Shutdown() })

	oversized := fmt.Sprintf(`{"name":%q,"email":"ada@example.com"}`, strings.Repeat("a", 512))
	res, err := http.Post("http://"+listener.Addr().String()+"/api/v1/users",
		fiber.MIMEApplicationJSON, strings.NewReader(oversized))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusRequestEntityTooLarge)
	}
	if got := decode[response.ErrorResponse](t, res).Error.Code; got != "PAYLOAD_TOO_LARGE" {
		t.Errorf("code = %q, want %q", got, "PAYLOAD_TOO_LARGE")
	}
}

// TestAccessLogReportsTheMappedStatus guards a real defect: Fiber invokes the
// error handler above the middleware chain, so the logging middleware must
// derive the status from the error instead of reading the not-yet-written
// response status.
func TestAccessLogReportsTheMappedStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		wantStatus float64
		wantLevel  string
	}{
		{"success", nil, 200, "INFO"},
		{"not found", domain.ErrNotFound, 404, "WARN"},
		{"invalid input", domain.ErrInvalidInput, 400, "WARN"},
		{"internal error", errors.New("boom"), 500, "ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			app := transporthttp.NewServer(testConfig(), logger, transporthttp.Handlers{
				Health: handler.NewHealthHandler(),
				User: handler.NewUserHandler(stubUseCases{
					listFn: func(context.Context) ([]domain.User, error) { return nil, tt.err },
				}),
			})

			doRequest(t, app, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))

			entry := findAccessLog(t, logs.Bytes())
			if entry["status"] != tt.wantStatus {
				t.Errorf("logged status = %v, want %v", entry["status"], tt.wantStatus)
			}
			if entry["level"] != tt.wantLevel {
				t.Errorf("logged level = %v, want %v", entry["level"], tt.wantLevel)
			}
			if entry["request_id"] == "" {
				t.Error("access log must carry the request_id")
			}
			for _, field := range []string{"method", "path", "duration_ms"} {
				if _, ok := entry[field]; !ok {
					t.Errorf("access log is missing the %q field", field)
				}
			}
		})
	}
}

// findAccessLog returns the decoded "http request" entry from a slog JSON stream.
func findAccessLog(t *testing.T, raw []byte) map[string]any {
	t.Helper()

	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		if entry["msg"] == "http request" {
			return entry
		}
	}
	t.Fatalf("no access log entry found in: %s", raw)
	return nil
}
