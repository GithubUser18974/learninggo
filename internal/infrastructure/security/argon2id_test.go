package security

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

// testParams keep tests fast; production uses DefaultArgon2idParams.
var testParams = Argon2idParams{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

// decodePHC parses the hash produced by Hash so tests can recompute it
// independently with the reference argon2 package.
func decodePHC(t *testing.T, encoded string) (m, iter uint32, p uint8, salt, key []byte) {
	t.Helper()
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		t.Fatalf("unexpected hash format: %q", encoded)
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &iter, &p); err != nil {
		t.Fatalf("parse params: %v", err)
	}
	var err error
	if salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil {
		t.Fatalf("decode salt: %v", err)
	}
	if key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil {
		t.Fatalf("decode key: %v", err)
	}
	return m, iter, p, salt, key
}

func TestArgon2idHasherProducesVerifiablePHCHash(t *testing.T) {
	h, err := NewArgon2idHasher(testParams, 1)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := h.Hash(context.Background(), "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encoded, "correct horse battery") {
		t.Fatal("hash must not contain the plaintext")
	}

	m, iter, p, salt, key := decodePHC(t, encoded)
	if m != testParams.MemoryKiB || iter != testParams.Iterations || p != testParams.Parallelism {
		t.Fatalf("params = m=%d t=%d p=%d, want %+v", m, iter, p, testParams)
	}
	if len(salt) != int(testParams.SaltLength) || len(key) != int(testParams.KeyLength) {
		t.Fatalf("salt/key length = %d/%d", len(salt), len(key))
	}

	if want := argon2.IDKey([]byte("correct horse battery"), salt, iter, m, p, uint32(len(key))); !bytes.Equal(key, want) {
		t.Fatal("hash does not verify against the same password")
	}
	if other := argon2.IDKey([]byte("wrong password!"), salt, iter, m, p, uint32(len(key))); bytes.Equal(key, other) {
		t.Fatal("hash verifies against a different password")
	}
}

func TestArgon2idHasherUsesUniqueSalts(t *testing.T) {
	h, err := NewArgon2idHasher(testParams, 1)
	if err != nil {
		t.Fatal(err)
	}
	a, err := h.Hash(context.Background(), "same password here")
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Hash(context.Background(), "same password here")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestArgon2idHasherRespectsContextWhenSaturated(t *testing.T) {
	h, err := NewArgon2idHasher(testParams, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Occupy the only slot so the next Hash call has to wait.
	h.slots <- struct{}{}
	defer func() { <-h.slots }()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err = h.Hash(ctx, "whatever password")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

func TestNewArgon2idHasherRejectsUnsafeConfig(t *testing.T) {
	if _, err := NewArgon2idHasher(testParams, 0); err == nil {
		t.Fatal("maxConcurrent 0 must be rejected")
	}
	weak := testParams
	weak.SaltLength = 8
	if _, err := NewArgon2idHasher(weak, 1); err == nil {
		t.Fatal("salt shorter than 16 bytes must be rejected")
	}
}

func TestDefaultParamsMatchRFC9106SecondRecommendation(t *testing.T) {
	want := Argon2idParams{MemoryKiB: 65536, Iterations: 3, Parallelism: 4, SaltLength: 16, KeyLength: 32}
	if DefaultArgon2idParams != want {
		t.Fatalf("DefaultArgon2idParams = %+v, want %+v; changing them is a security decision", DefaultArgon2idParams, want)
	}
}
