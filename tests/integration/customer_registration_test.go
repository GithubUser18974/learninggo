//go:build integration

// Package integration tests the application against a real PostgreSQL
// database with migrations applied.
//
// Run with:
//
//	TEST_DATABASE_URL=postgres://... go test -tags=integration ./tests/integration/...
//
// The tests TRUNCATE the customers table: never point TEST_DATABASE_URL at a
// database whose data matters.
package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"learninggo/internal/application/usecases"
	"learninggo/internal/delivery/http/handlers"
	"learninggo/internal/delivery/http/middleware"
	"learninggo/internal/delivery/http/routes"
	"learninggo/internal/domain/entities"
	domainerrors "learninggo/internal/domain/errors"
	"learninggo/internal/domain/valueobjects"
	"learninggo/internal/infrastructure/database/postgres"
	"learninggo/internal/infrastructure/security"
	"learninggo/internal/infrastructure/system"
	"learninggo/internal/shared/i18n"
)

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, postgres.PoolConfig{URL: url, MaxConns: 20, ConnectTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, "TRUNCATE customers"); err != nil {
		t.Fatalf("truncate customers (are migrations applied?): %v", err)
	}
	return pool
}

func newCustomer(t *testing.T, id, email string) *entities.Customer {
	t.Helper()
	e, err := valueobjects.NewEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := valueobjects.NewFullName("Test Customer")
	country, _ := valueobjects.NewCountryCode("DE")
	lang, _ := valueobjects.NewLanguageTag("de-DE")
	c, err := entities.NewCustomer(entities.NewCustomerParams{
		ID: id, Email: e, PasswordHash: "$argon2id$test", FullName: name, Country: country, Language: lang,
		Now: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCustomerRepositoryCreateAndDuplicate(t *testing.T) {
	pool := openPool(t)
	repo := postgres.NewCustomerRepository(pool, 3*time.Second)
	ctx := context.Background()

	ids := system.UUIDv7Generator{}
	id1, _ := ids.NewID()
	id2, _ := ids.NewID()

	if err := repo.Create(ctx, newCustomer(t, id1, "dup@example.com")); err != nil {
		t.Fatalf("create: %v", err)
	}
	err := repo.Create(ctx, newCustomer(t, id2, "dup@example.com"))
	if !errors.Is(err, domainerrors.ErrEmailAlreadyRegistered) {
		t.Fatalf("duplicate err = %v, want ErrEmailAlreadyRegistered", err)
	}
}

func TestCustomerRepositoryOtherConstraintErrorsAreNotReportedAsDuplicates(t *testing.T) {
	pool := openPool(t)
	repo := postgres.NewCustomerRepository(pool, 3*time.Second)

	id, _ := system.UUIDv7Generator{}.NewID()
	first := newCustomer(t, id, "first@example.com")
	if err := repo.Create(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	// Same primary key, different email: a unique violation on another
	// constraint must surface as an infrastructure error.
	second := newCustomer(t, id, "second@example.com")
	err := repo.Create(context.Background(), second)
	if err == nil || errors.Is(err, domainerrors.ErrEmailAlreadyRegistered) {
		t.Fatalf("err = %v, want a non-duplicate-email error", err)
	}
}

func TestConcurrentRegistrationsOfSameEmailCreateOneAccount(t *testing.T) {
	pool := openPool(t)
	hasher, err := security.NewArgon2idHasher(security.Argon2idParams{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}, 8)
	if err != nil {
		t.Fatal(err)
	}
	uc := usecases.NewRegisterCustomer(postgres.NewCustomerRepository(pool, 3*time.Second), hasher, system.UUIDv7Generator{}, system.UTCClock{})

	const attempts = 15
	var (
		wg                   sync.WaitGroup
		mu                   sync.Mutex
		successes, conflicts int
	)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := uc.Execute(context.Background(), dtoInput("race@example.com"))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				successes++
			case errors.Is(err, domainerrors.ErrEmailAlreadyRegistered):
				conflicts++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()

	if successes != 1 || conflicts != attempts-1 {
		t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
	}
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM customers WHERE email = $1", "race@example.com").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("rows = %d, want 1", count)
	}
}

func TestRegisterEndpointEndToEnd(t *testing.T) {
	pool := openPool(t)
	hasher, err := security.NewArgon2idHasher(security.DefaultArgon2idParams, 2)
	if err != nil {
		t.Fatal(err)
	}
	limiter := middleware.NewIPRateLimiter(60, 10, time.Minute)
	t.Cleanup(limiter.Stop)

	bundle, err := i18n.NewBundle()
	if err != nil {
		t.Fatal(err)
	}

	handler := routes.New(routes.Dependencies{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		I18n:   bundle,
		Auth: handlers.NewAuthHandler(usecases.NewRegisterCustomer(
			postgres.NewCustomerRepository(pool, 3*time.Second), hasher, system.UUIDv7Generator{}, system.UTCClock{})),
		Health:            handlers.NewHealthHandler(pool),
		RegisterRateLimit: limiter,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	body := `{"email":"  Mohamed@Example.COM ","password":"كلمة مرور طويلة جداً","full_name":"محمد  العربي","country_code":"eg","language":"ar-eg"}`
	resp, err := http.Post(srv.URL+"/api/v1/auth/register", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d body %s", resp.StatusCode, b)
	}

	var (
		email, hash, name, country, lang, status string
		createdAt                                time.Time
	)
	err = pool.QueryRow(context.Background(),
		"SELECT email, password_hash, full_name, country_code, language_tag, status, created_at FROM customers").
		Scan(&email, &hash, &name, &country, &lang, &status, &createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if email != "mohamed@example.com" || name != "محمد العربي" || country != "EG" || lang != "ar-EG" || status != "active" {
		t.Fatalf("stored row = %q %q %q %q %q", email, name, country, lang, status)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("stored hash has unexpected format: %q", hash)
	}
	if time.Since(createdAt) > time.Minute {
		t.Fatalf("created_at looks wrong: %v", createdAt)
	}

	// Readiness reflects the live database.
	ready, err := http.Get(srv.URL + "/health/ready")
	if err != nil {
		t.Fatal(err)
	}
	ready.Body.Close()
	if ready.StatusCode != http.StatusOK {
		t.Fatalf("ready = %d", ready.StatusCode)
	}
}
