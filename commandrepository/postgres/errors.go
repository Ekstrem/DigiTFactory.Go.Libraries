package postgres

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ErrVersionConflict identifies an optimistic event-stream version conflict.
// Use errors.Is with this sentinel and errors.As with *VersionConflictError.
var ErrVersionConflict = errors.New("event stream version conflict")

// VersionConflictError reports the stream version observed after acquiring the
// transaction-scoped stream lock. ActualVersion is zero for an empty stream.
type VersionConflictError struct {
	ID              uuid.UUID
	ExpectedVersion int64
	ActualVersion   int64
}

func (e *VersionConflictError) Error() string {
	if e == nil {
		return ErrVersionConflict.Error()
	}
	return fmt.Sprintf("%v for aggregate %s: expected %d, actual %d", ErrVersionConflict, e.ID, e.ExpectedVersion, e.ActualVersion)
}

// Unwrap makes every VersionConflictError match ErrVersionConflict with errors.Is.
func (e *VersionConflictError) Unwrap() error { return ErrVersionConflict }

// VersionConflict is a short alias retained for callers that prefer the domain
// name over the conventional Go Error suffix.
type VersionConflict = VersionConflictError
