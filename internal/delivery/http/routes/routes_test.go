package routes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"learninggo/internal/application/usecases"
	"learninggo/internal/delivery/http/handlers"
	"learninggo/internal/delivery/http/middleware"
	"learninggo/internal/delivery/http/responses"
	"learninggo/internal/domain/entities"
	domainerrors "learninggo/internal/domain/errors"
	"learninggo/internal/infrastructure/security"
	"learninggo/internal/infrastructure/system"
	"learninggo/internal/shared/i18n"
)

// These tests exercise the full HTTP stack (router, middleware, handler,
// use case, real Argon2id hasher) with an in-memory repository in place of
// PostgreSQL. The PostgreSQL repository is covered by tests/integration.

type memoryRepo struct {
	mu        sync.Mutex
	customers map[string]*entities.Customer
	err       error
}

func (r *memoryRepo) Create(_ context.Context, c *entities.Customer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	if _, ok := r.customers[c.Email.String()]; ok {
		return domainerrors.ErrEmailAlreadyRegistered
	}
	r.customers[c.Email.String()] = c
	return nil
}

type stubPinger struct{ err error }

func (p stubPinger) Ping(context.Context) error { return p.err }

type testServer struct {
	handler http.Handler
	repo    *memoryRepo
}

func newTestServer(t *testing.T, ratePerMinute, burst int, db stubPinger) *testServer {
	t.Helper()
	hasher, err := security.NewArgon2idHasher(security.Argon2idParams{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}, 2)
	if err != nil {
		t.Fatal(err)
	}
	repo := &memoryRepo{customers: map[string]*entities.Customer{}}
	limiter := middleware.NewIPRateLimiter(ratePerMinute, burst, time.Minute)
	t.Cleanup(limiter.Stop)
	bundle, err := i18n.NewBundle()
	if err != nil {
		t.Fatal(err)
	}

	h := New(Dependencies{
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		I18n:              bundle,
		Auth:              handlers.NewAuthHandler(usecases.NewRegisterCustomer(repo, hasher, system.UUIDv7Generator{}, system.UTCClock{})),
		Health:            handlers.NewHealthHandler(db),
		RegisterRateLimit: limiter,
	})
	return &testServer{handler: h, repo: repo}
}

const validBody = `{"email":"jane@example.com","password":"correct horse battery","full_name":"Jane Doe","country_code":"EG","language":"ar-EG"}`

func (s *testServer) do(method, path, contentType, body, remoteIP string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if remoteIP == "" {
		remoteIP = "203.0.113.10"
	}
	req.RemoteAddr = remoteIP + ":51234"
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func (s *testServer) register(body string) *httptest.ResponseRecorder {
	return s.do(http.MethodPost, "/api/v1/auth/register", "application/json", body, "")
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) responses.ErrorBody {
	t.Helper()
	var env responses.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	if env.Error.RequestID == "" || env.Error.RequestID != rec.Header().Get(middleware.RequestIDHeader) {
		t.Fatalf("error request_id %q must match header %q", env.Error.RequestID, rec.Header().Get(middleware.RequestIDHeader))
	}
	return env.Error
}

func TestRegisterCreatesCustomer(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})
	rec := s.register(validBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content type = %q", ct)
	}

	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "email", "full_name", "country_code", "language", "status", "created_at"} {
		if _, ok := env.Data[key]; !ok {
			t.Errorf("response is missing %q", key)
		}
	}
	for _, forbidden := range []string{"password", "password_hash", "PasswordHash"} {
		if _, ok := env.Data[forbidden]; ok {
			t.Errorf("response must never contain %q", forbidden)
		}
	}
	if strings.Contains(rec.Body.String(), "argon2id") || strings.Contains(rec.Body.String(), "correct horse") {
		t.Fatal("response leaks the password or its hash")
	}

	stored := s.repo.customers["jane@example.com"]
	if stored == nil || !strings.HasPrefix(stored.PasswordHash, "$argon2id$") {
		t.Fatalf("stored customer must have an argon2id hash, got %+v", stored)
	}
}

func TestRegisterErrors(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
		wantCode    string
	}{
		{"wrong content type", "text/plain", validBody, http.StatusUnsupportedMediaType, responses.CodeUnsupportedMediaType},
		{"missing content type", "", validBody, http.StatusUnsupportedMediaType, responses.CodeUnsupportedMediaType},
		{"content type with charset is fine but bad json", "application/json; charset=utf-8", `{"email":`, http.StatusBadRequest, responses.CodeMalformedJSON},
		{"unknown field (mass assignment)", "application/json", `{"email":"a@example.com","status":"admin"}`, http.StatusBadRequest, responses.CodeMalformedJSON},
		{"wrong field type", "application/json", `{"email":123}`, http.StatusBadRequest, responses.CodeMalformedJSON},
		{"two objects", "application/json", validBody + validBody, http.StatusBadRequest, responses.CodeMalformedJSON},
		{"array instead of object", "application/json", `[]`, http.StatusBadRequest, responses.CodeMalformedJSON},
		{"oversized body", "application/json", `{"full_name":"` + strings.Repeat("a", 9000) + `"}`, http.StatusRequestEntityTooLarge, responses.CodePayloadTooLarge},
		{"empty object", "application/json", `{}`, http.StatusUnprocessableEntity, responses.CodeValidationFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestServer(t, 60, 100, stubPinger{})
			rec := s.do(http.MethodPost, "/api/v1/auth/register", tt.contentType, tt.body, "")
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if got := decodeError(t, rec); got.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q", got.Code, tt.wantCode)
			}
			if len(s.repo.customers) != 0 {
				t.Fatal("nothing must be stored on error")
			}
		})
	}
}

func TestRegisterValidationDetails(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})
	rec := s.register(`{"email":"bad","password":"short","full_name":"Jane","country_code":"EG","language":"en"}`)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	body := decodeError(t, rec)
	fields := map[string]string{}
	for _, d := range body.Details {
		fields[d.Field] = d.Code
	}
	if fields["email"] != domainerrors.CodeInvalidFormat || fields["password"] != domainerrors.CodeTooShort || len(fields) != 2 {
		t.Fatalf("details = %+v", body.Details)
	}
	if strings.Contains(rec.Body.String(), "short\"") {
		t.Fatal("error response must not echo the password")
	}
}

func TestRegisterDuplicateEmailReturnsConflict(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})
	if rec := s.register(validBody); rec.Code != http.StatusCreated {
		t.Fatalf("first registration: %d %s", rec.Code, rec.Body.String())
	}
	rec := s.register(strings.Replace(validBody, "jane@example.com", "JANE@Example.com", 1))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec); got.Code != responses.CodeEmailAlreadyRegistered {
		t.Fatalf("code = %q", got.Code)
	}
}

func TestRegisterInternalErrorDoesNotLeakDetails(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})
	s.repo.err = errors.New(`pq: relation "customers" does not exist at 10.0.0.5`)

	rec := s.register(validBody)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decodeError(t, rec); got.Code != responses.CodeInternal {
		t.Fatalf("code = %q", got.Code)
	}
	if strings.Contains(rec.Body.String(), "relation") || strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Fatalf("internal details leaked: %s", rec.Body.String())
	}
}

func TestRegisterIsRateLimitedPerIP(t *testing.T) {
	s := newTestServer(t, 1, 2, stubPinger{})
	invalid := `{}` // cheap requests still count against the limit

	for i := 0; i < 2; i++ {
		if rec := s.register(invalid); rec.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d limited too early", i+1)
		}
	}
	rec := s.register(invalid)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 must include Retry-After")
	}
	if got := decodeError(t, rec); got.Code != responses.CodeRateLimited {
		t.Fatalf("code = %q", got.Code)
	}

	// A different client IP has its own budget.
	other := s.do(http.MethodPost, "/api/v1/auth/register", "application/json", invalid, "198.51.100.7")
	if other.Code == http.StatusTooManyRequests {
		t.Fatal("another IP must not be limited")
	}
}

func TestRouting(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})

	rec := s.do(http.MethodGet, "/api/v1/auth/register", "", "", "")
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("GET register: status %d allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	if got := decodeError(t, rec); got.Code != responses.CodeMethodNotAllowed {
		t.Fatalf("code = %q", got.Code)
	}

	rec = s.do(http.MethodGet, "/nope", "", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown path: status %d", rec.Code)
	}
	if got := decodeError(t, rec); got.Code != responses.CodeNotFound {
		t.Fatalf("code = %q", got.Code)
	}
}

func TestSecurityHeadersAndRequestID(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})
	rec := s.do(http.MethodGet, "/health/live", "", "", "")

	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Cache-Control":          "no-store",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("CORS must not be enabled by default")
	}
	if len(rec.Header().Get(middleware.RequestIDHeader)) != 32 {
		t.Errorf("generated request id = %q, want 32 hex chars", rec.Header().Get(middleware.RequestIDHeader))
	}

	// A safe upstream ID is propagated; an unsafe one is replaced.
	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	req.Header.Set(middleware.RequestIDHeader, "gateway-abc.123")
	rec = httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if got := rec.Header().Get(middleware.RequestIDHeader); got != "gateway-abc.123" {
		t.Errorf("safe request id not propagated: %q", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/health/live", nil)
	req.Header.Set(middleware.RequestIDHeader, "evil\ninjected log line")
	rec = httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if got := rec.Header().Get(middleware.RequestIDHeader); strings.Contains(got, "evil") {
		t.Errorf("unsafe request id must be replaced, got %q", got)
	}
}

func TestHealthProbes(t *testing.T) {
	healthy := newTestServer(t, 60, 10, stubPinger{})
	if rec := healthy.do(http.MethodGet, "/health/live", "", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("live = %d", rec.Code)
	}
	if rec := healthy.do(http.MethodGet, "/health/ready", "", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("ready = %d", rec.Code)
	}

	down := newTestServer(t, 60, 10, stubPinger{err: errors.New("dial tcp 10.0.0.5:5432: refused")})
	if rec := down.do(http.MethodGet, "/health/live", "", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("live must not depend on the database, got %d", rec.Code)
	}
	rec := down.do(http.MethodGet, "/health/ready", "", "", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready = %d, want 503", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "10.0.0.5") {
		t.Fatal("readiness must not leak infrastructure details")
	}
}

func (s *testServer) registerIn(lang, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", lang)
	req.RemoteAddr = "203.0.113.10:51234"
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func TestValidationErrorsAreLocalized(t *testing.T) {
	body := `{"email":"bad","password":"short","full_name":"Jane","country_code":"EG","language":"en"}`
	tests := []struct {
		acceptLanguage string
		wantLanguage   string
		wantTop        string
		wantPassword   string
	}{
		{"", "en", "The request contains invalid fields.", "Password must be at least 12 characters."},
		{"en-US", "en", "The request contains invalid fields.", "Password must be at least 12 characters."},
		{"ar-EG,ar;q=0.9", "ar", "يحتوي الطلب على حقول غير صالحة.", "يجب ألا تقل كلمة المرور عن ١٢ حرفًا."},
		{"fr-FR", "en", "The request contains invalid fields.", "Password must be at least 12 characters."},
	}
	for _, tt := range tests {
		t.Run("lang="+tt.acceptLanguage, func(t *testing.T) {
			s := newTestServer(t, 60, 10, stubPinger{})
			rec := s.registerIn(tt.acceptLanguage, body)

			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d", rec.Code)
			}
			if got := rec.Header().Get("Content-Language"); got != tt.wantLanguage {
				t.Errorf("Content-Language = %q, want %q", got, tt.wantLanguage)
			}
			if !strings.Contains(rec.Header().Get("Vary"), "Accept-Language") {
				t.Error("responses must vary by Accept-Language")
			}

			got := decodeError(t, rec)
			if got.Message != tt.wantTop {
				t.Errorf("message = %q, want %q", got.Message, tt.wantTop)
			}
			for _, d := range got.Details {
				if d.Field != "password" {
					continue
				}
				if d.Message != tt.wantPassword {
					t.Errorf("password message = %q, want %q", d.Message, tt.wantPassword)
				}
				// Code and params are language-neutral, for clients that
				// translate on their side.
				if d.Code != domainerrors.CodeTooShort || d.Params["min"] != 12 {
					t.Errorf("password code/params = %s %v", d.Code, d.Params)
				}
			}
		})
	}
}

func TestNonValidationErrorsAreLocalized(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})
	if rec := s.registerIn("ar", validBody); rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	rec := s.registerIn("ar", validBody)
	if got := decodeError(t, rec); got.Message != "يوجد حساب مسجّل بهذا البريد الإلكتروني بالفعل." {
		t.Fatalf("409 message = %q", got.Message)
	}

	req := httptest.NewRequest(http.MethodGet, "/nope", nil)
	req.Header.Set("Accept-Language", "ar")
	rec = httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if got := decodeError(t, rec); got.Message != "المورد المطلوب غير موجود." {
		t.Fatalf("404 message = %q", got.Message)
	}
}

func TestRateLimitErrorIsLocalized(t *testing.T) {
	s := newTestServer(t, 1, 1, stubPinger{})
	s.registerIn("ar", `{}`)
	rec := s.registerIn("ar", `{}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := decodeError(t, rec); got.Message != "طلبات كثيرة جدًا. يرجى المحاولة مرة أخرى لاحقًا." {
		t.Fatalf("429 message = %q", got.Message)
	}
}

func TestMalformedJSONDoesNotLeakDecoderDetails(t *testing.T) {
	s := newTestServer(t, 60, 10, stubPinger{})
	rec := s.registerIn("en", `{"email":"a@example.com","status":"admin"}`)
	got := decodeError(t, rec)
	if strings.Contains(got.Message, "json:") || strings.Contains(got.Message, "status") {
		t.Fatalf("technical decoder text leaked: %q", got.Message)
	}
}
