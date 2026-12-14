// Package interfaces declares the technical capabilities that application use
// cases depend on. Infrastructure provides the implementations, which keeps
// use cases free of concrete libraries and easy to test.
package interfaces

import (
	"context"
	"time"
)

// PasswordHasher turns a plaintext password into an encoded, salted hash.
type PasswordHasher interface {
	// Hash returns a self-describing encoded hash (algorithm, parameters,
	// salt and digest). It may block while waiting for hashing capacity and
	// must return ctx.Err() if ctx is done first.
	Hash(ctx context.Context, plaintext string) (string, error)
}

// IDGenerator produces globally unique entity identifiers.
type IDGenerator interface {
	NewID() (string, error)
}

// Clock returns the current time. Injected so tests can control time.
type Clock interface {
	Now() time.Time
}
