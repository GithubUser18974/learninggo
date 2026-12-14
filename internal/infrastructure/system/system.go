// Package system provides implementations of basic runtime services (time,
// identifiers) behind the application's interfaces.
package system

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// UTCClock returns the current time in UTC.
type UTCClock struct{}

// Now returns the current UTC time.
func (UTCClock) Now() time.Time {
	return time.Now().UTC()
}

// UUIDv7Generator generates RFC 9562 version 7 UUIDs.
//
// UUIDv7 starts with a millisecond timestamp, so new IDs are roughly ordered
// in time. That keeps B-tree primary-key inserts local (better than random
// UUIDv4) while remaining unguessable enough for public identifiers thanks
// to its random part. IDs are never used as authorization: every access
// still has to be checked.
type UUIDv7Generator struct{}

// NewID returns a new UUIDv7 in its canonical string form.
func (UUIDv7Generator) NewID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("generate uuidv7: %w", err)
	}
	return id.String(), nil
}
