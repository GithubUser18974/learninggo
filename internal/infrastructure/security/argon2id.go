// Package security contains infrastructure implementations of
// security-sensitive primitives, such as password hashing.
package security

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

// Argon2idParams are the Argon2id cost parameters.
type Argon2idParams struct {
	// MemoryKiB is the memory cost in KiB.
	MemoryKiB uint32
	// Iterations is the time cost (number of passes over memory).
	Iterations uint32
	// Parallelism is the number of lanes (threads) used per hash.
	Parallelism uint8
	// SaltLength is the random salt length in bytes.
	SaltLength uint32
	// KeyLength is the derived key length in bytes.
	KeyLength uint32
}

// DefaultArgon2idParams follows the second recommended option of RFC 9106
// §4 (64 MiB memory, 3 passes, 4 lanes, 128-bit salt, 256-bit tag), intended
// for environments where 2 GiB per hash is not affordable.
//
// SECURITY: these values are a deliberate security decision and are not
// read from configuration, so lowering them requires a reviewed code change.
// Each encoded hash records its own parameters, so raising them later does
// not invalidate existing hashes.
var DefaultArgon2idParams = Argon2idParams{
	MemoryKiB:   64 * 1024,
	Iterations:  3,
	Parallelism: 4,
	SaltLength:  16,
	KeyLength:   32,
}

// Argon2idHasher hashes passwords with Argon2id (RFC 9106), the algorithm
// recommended by OWASP for password storage.
//
// Concurrency: every hash allocates Params.MemoryKiB of memory, so a burst
// of registrations could exhaust the process memory. A semaphore bounds the
// number of hashes running at the same time; peak hashing memory is
// MemoryKiB × maxConcurrent. Callers beyond that limit wait until capacity
// frees up or their context is cancelled.
type Argon2idHasher struct {
	params Argon2idParams
	slots  chan struct{}
}

// NewArgon2idHasher returns a hasher that runs at most maxConcurrent hashes
// at once.
func NewArgon2idHasher(params Argon2idParams, maxConcurrent int) (*Argon2idHasher, error) {
	if maxConcurrent < 1 {
		return nil, errors.New("argon2id: maxConcurrent must be at least 1")
	}
	if params.MemoryKiB == 0 || params.Iterations == 0 || params.Parallelism == 0 || params.SaltLength < 16 || params.KeyLength < 16 {
		return nil, errors.New("argon2id: invalid parameters")
	}
	return &Argon2idHasher{params: params, slots: make(chan struct{}, maxConcurrent)}, nil
}

// Hash returns the password hash in the PHC string format used by the
// reference implementation, for example:
//
//	$argon2id$v=19$m=65536,t=3,p=4$<base64 salt>$<base64 hash>
//
// Salt and hash use unpadded standard base64. Storing the parameters with
// the hash lets the login flow verify old hashes after the costs change.
func (h *Argon2idHasher) Hash(ctx context.Context, plaintext string) (string, error) {
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		return "", fmt.Errorf("argon2id: waiting for hashing capacity: %w", ctx.Err())
	}
	defer func() { <-h.slots }()

	salt := make([]byte, h.params.SaltLength)
	// crypto/rand is a CSPRNG; a predictable salt would allow precomputation.
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("argon2id: generate salt: %w", err)
	}

	key := argon2.IDKey([]byte(plaintext), salt, h.params.Iterations, h.params.MemoryKiB, h.params.Parallelism, h.params.KeyLength)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		h.params.MemoryKiB, h.params.Iterations, h.params.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}
