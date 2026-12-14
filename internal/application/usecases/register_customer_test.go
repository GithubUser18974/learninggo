package usecases

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"learninggo/internal/application/dto"
	"learninggo/internal/domain/entities"
	domainerrors "learninggo/internal/domain/errors"
)

// memoryCustomerRepo is an in-memory repository that enforces email
// uniqueness atomically, like the real database constraint.
type memoryCustomerRepo struct {
	mu      sync.Mutex
	byEmail map[string]*entities.Customer
	err     error
}

func newMemoryCustomerRepo() *memoryCustomerRepo {
	return &memoryCustomerRepo{byEmail: map[string]*entities.Customer{}}
}

func (r *memoryCustomerRepo) Create(_ context.Context, c *entities.Customer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	if _, ok := r.byEmail[c.Email.String()]; ok {
		return domainerrors.ErrEmailAlreadyRegistered
	}
	r.byEmail[c.Email.String()] = c
	return nil
}

// recordingHasher returns a predictable "hash" and records what it hashed.
type recordingHasher struct {
	mu     sync.Mutex
	inputs []string
	err    error
}

func (h *recordingHasher) Hash(_ context.Context, plaintext string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err != nil {
		return "", h.err
	}
	h.inputs = append(h.inputs, plaintext)
	return "hashed:" + plaintext, nil
}

type sequenceIDs struct {
	mu sync.Mutex
	n  int
}

func (s *sequenceIDs) NewID() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	return fmt.Sprintf("id-%d", s.n), nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func validInput() dto.RegisterCustomerInput {
	return dto.RegisterCustomerInput{
		Email:       " Jane.Doe@Example.com ",
		Password:    "correct horse battery",
		FullName:    "  Jane   Doe ",
		CountryCode: "eg",
		Language:    "AR-eg",
	}
}

func newTestUseCase(repo *memoryCustomerRepo, hasher *recordingHasher) *RegisterCustomer {
	// A non-UTC clock proves the use case stores UTC.
	cairo := time.FixedZone("EET", 2*60*60)
	return NewRegisterCustomer(repo, hasher, &sequenceIDs{}, fixedClock{t: time.Date(2026, 12, 14, 12, 0, 0, 0, cairo)})
}

func TestRegisterCustomerSuccess(t *testing.T) {
	repo := newMemoryCustomerRepo()
	hasher := &recordingHasher{}
	uc := newTestUseCase(repo, hasher)

	out, err := uc.Execute(context.Background(), validInput())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := dto.RegisterCustomerOutput{
		ID:          "id-1",
		Email:       "jane.doe@example.com",
		FullName:    "Jane Doe",
		CountryCode: "EG",
		Language:    "ar-EG",
		Status:      "active",
		CreatedAt:   time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC),
	}
	if out != want {
		t.Fatalf("output = %+v\nwant     %+v", out, want)
	}

	stored := repo.byEmail["jane.doe@example.com"]
	if stored == nil {
		t.Fatal("customer was not stored")
	}
	if stored.PasswordHash != "hashed:correct horse battery" {
		t.Fatalf("stored hash = %q, want the hasher's output", stored.PasswordHash)
	}
	if stored.CreatedAt.Location() != time.UTC || !stored.CreatedAt.Equal(stored.UpdatedAt) {
		t.Fatalf("timestamps must be equal and UTC, got %v / %v", stored.CreatedAt, stored.UpdatedAt)
	}
}

func TestRegisterCustomerReportsAllViolations(t *testing.T) {
	repo := newMemoryCustomerRepo()
	hasher := &recordingHasher{}
	uc := newTestUseCase(repo, hasher)

	_, err := uc.Execute(context.Background(), dto.RegisterCustomerInput{
		Email:       "not-an-email",
		Password:    "short",
		FullName:    "",
		CountryCode: "XX",
		Language:    "und",
	})

	var vErr *domainerrors.ValidationError
	if !errors.As(err, &vErr) {
		t.Fatalf("err = %v, want *ValidationError", err)
	}
	got := map[string]string{}
	for _, v := range vErr.Violations {
		got[v.Field] = v.Code
	}
	want := map[string]string{
		"email":        domainerrors.CodeInvalidFormat,
		"password":     domainerrors.CodeTooShort,
		"full_name":    domainerrors.CodeRequired,
		"country_code": domainerrors.CodeInvalidValue,
		"language":     domainerrors.CodeInvalidValue,
	}
	for field, code := range want {
		if got[field] != code {
			t.Errorf("violation[%s] = %q, want %q", field, got[field], code)
		}
	}
	if len(hasher.inputs) != 0 {
		t.Fatal("password must not be hashed when validation fails")
	}
	if len(repo.byEmail) != 0 {
		t.Fatal("nothing must be stored when validation fails")
	}
}

func TestRegisterCustomerRejectsDuplicateEmailCaseInsensitively(t *testing.T) {
	repo := newMemoryCustomerRepo()
	uc := newTestUseCase(repo, &recordingHasher{})

	if _, err := uc.Execute(context.Background(), validInput()); err != nil {
		t.Fatal(err)
	}

	second := validInput()
	second.Email = "JANE.DOE@EXAMPLE.COM"
	_, err := uc.Execute(context.Background(), second)
	if !errors.Is(err, domainerrors.ErrEmailAlreadyRegistered) {
		t.Fatalf("err = %v, want ErrEmailAlreadyRegistered", err)
	}
}

func TestRegisterCustomerConcurrentDuplicatesOnlyOneSucceeds(t *testing.T) {
	repo := newMemoryCustomerRepo()
	uc := newTestUseCase(repo, &recordingHasher{})

	const attempts = 20
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		successes int
		conflicts int
	)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := uc.Execute(context.Background(), validInput())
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
		t.Fatalf("successes=%d conflicts=%d, want 1 and %d", successes, conflicts, attempts-1)
	}
}

func TestRegisterCustomerWrapsInfrastructureErrors(t *testing.T) {
	t.Run("repository failure", func(t *testing.T) {
		repo := newMemoryCustomerRepo()
		repo.err = errors.New("connection reset")
		_, err := newTestUseCase(repo, &recordingHasher{}).Execute(context.Background(), validInput())
		if err == nil || !strings.Contains(err.Error(), "store customer") || !strings.Contains(err.Error(), "connection reset") {
			t.Fatalf("err = %v, want wrapped repository error", err)
		}
	})

	t.Run("hasher timeout", func(t *testing.T) {
		hasher := &recordingHasher{err: context.DeadlineExceeded}
		_, err := newTestUseCase(newMemoryCustomerRepo(), hasher).Execute(context.Background(), validInput())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want it to wrap context.DeadlineExceeded", err)
		}
	})
}
