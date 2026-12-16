package mongo

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
)

var (
	// ErrNotFound identifies a requested event, snapshot, or state that does not exist.
	ErrNotFound = errors.New("mongo event store: not found")
	// ErrConflict identifies an immutable duplicate key or payload conflict.
	ErrConflict = errors.New("mongo event store: conflict")
	// ErrVersionConflict identifies an optimistic concurrency failure.
	ErrVersionConflict = errors.New("mongo event store: version conflict")
	// ErrUnsupported identifies an operation that a storage strategy cannot perform honestly.
	ErrUnsupported = errors.New("mongo event store: operation unsupported by strategy")
	// ErrInvalidDocument identifies an invalid aggregate identity, version, or BSON document.
	ErrInvalidDocument = errors.New("mongo event store: invalid document")
	// ErrInvalidOptions identifies invalid repository options.
	ErrInvalidOptions = errors.New("mongo event store: invalid options")
	// ErrInvalidState identifies an absent or malformed complete aggregate state.
	ErrInvalidState = errors.New("mongo event store: invalid full aggregate state")
	// ErrSnapshotStateRequired prevents an Nth-event append from silently skipping its snapshot.
	ErrSnapshotStateRequired = errors.New("mongo event store: full aggregate state required for automatic snapshot")
)

// NotFoundError describes the missing resource and its lookup identity.
// Version is zero for latest-resource lookups. CorrelationToken is set for
// correlation lookups; AggregateID is set for aggregate lookups.
type NotFoundError struct {
	Resource         string
	AggregateID      uuid.UUID
	Version          int64
	CorrelationToken uuid.UUID
}

func (e *NotFoundError) Error() string {
	if e == nil {
		return ErrNotFound.Error()
	}
	identity := e.AggregateID.String()
	if e.CorrelationToken != uuid.Nil {
		identity = "correlation " + e.CorrelationToken.String()
	}
	if e.Version > 0 {
		return fmt.Sprintf("%s %s for %s at version %d", e.Resource, ErrNotFound, identity, e.Version)
	}
	return fmt.Sprintf("%s %s for %s", e.Resource, ErrNotFound, identity)
}

// Unwrap makes NotFoundError match ErrNotFound.
func (e *NotFoundError) Unwrap() error { return ErrNotFound }

// ConflictError describes a duplicate immutable key or a different payload at
// an existing key. Cause retains the original driver error when one exists.
type ConflictError struct {
	Resource    string
	AggregateID uuid.UUID
	Version     int64
	Cause       error
}

func (e *ConflictError) Error() string {
	if e == nil {
		return ErrConflict.Error()
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s %v for aggregate %s at version %d: %v", e.Resource, ErrConflict, e.AggregateID, e.Version, e.Cause)
	}
	return fmt.Sprintf("%s %v for aggregate %s at version %d", e.Resource, ErrConflict, e.AggregateID, e.Version)
}

// Unwrap retains the driver error for errors.Is/errors.As.
func (e *ConflictError) Unwrap() error { return e.Cause }

// Is makes every ConflictError match ErrConflict.
func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

// VersionConflictError reports the expected and observed stream versions.
// ActualVersion is zero when the stream or state does not exist.
type VersionConflictError struct {
	AggregateID     uuid.UUID
	ExpectedVersion int64
	ActualVersion   int64
}

func (e *VersionConflictError) Error() string {
	if e == nil {
		return ErrVersionConflict.Error()
	}
	return fmt.Sprintf("%v for aggregate %s: expected %d, actual %d", ErrVersionConflict, e.AggregateID, e.ExpectedVersion, e.ActualVersion)
}

// Unwrap makes VersionConflictError match ErrVersionConflict.
func (e *VersionConflictError) Unwrap() error { return ErrVersionConflict }

// Is also classifies an optimistic version conflict as a general conflict.
func (e *VersionConflictError) Is(target error) bool {
	return target == ErrVersionConflict || target == ErrConflict
}

// InvalidDocumentError identifies the document field that failed validation or decoding.
type InvalidDocumentError struct {
	Document string
	Field    string
	Reason   string
}

func (e *InvalidDocumentError) Error() string {
	if e == nil {
		return ErrInvalidDocument.Error()
	}
	return fmt.Sprintf("%v %s field %q: %s", ErrInvalidDocument, e.Document, e.Field, e.Reason)
}

// Unwrap makes InvalidDocumentError match ErrInvalidDocument.
func (e *InvalidDocumentError) Unwrap() error { return ErrInvalidDocument }

// InvalidStateError describes malformed or missing full aggregate JSON.
type InvalidStateError struct {
	AggregateID uuid.UUID
	Version     int64
	Reason      string
}

func (e *InvalidStateError) Error() string {
	if e == nil {
		return ErrInvalidState.Error()
	}
	return fmt.Sprintf("%v for aggregate %s at version %d: %s", ErrInvalidState, e.AggregateID, e.Version, e.Reason)
}

// Unwrap makes InvalidStateError match ErrInvalidState.
func (e *InvalidStateError) Unwrap() error { return ErrInvalidState }

// SnapshotStateRequiredError reports the automatic snapshot that was not skipped.
type SnapshotStateRequiredError struct {
	AggregateID uuid.UUID
	Version     int64
	Interval    int
}

func (e *SnapshotStateRequiredError) Error() string {
	if e == nil {
		return ErrSnapshotStateRequired.Error()
	}
	return fmt.Sprintf("%v for aggregate %s at version %d (interval %d)", ErrSnapshotStateRequired, e.AggregateID, e.Version, e.Interval)
}

// Unwrap makes SnapshotStateRequiredError match ErrSnapshotStateRequired.
func (e *SnapshotStateRequiredError) Unwrap() error { return ErrSnapshotStateRequired }

// mapMongoError adds stable domain error identity without discarding the
// original context cancellation, deadline, or driver error chain.
func mapMongoError(resource string, id uuid.UUID, version int64, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return &NotFoundError{Resource: resource, AggregateID: id, Version: version}
	}
	if mongodriver.IsDuplicateKeyError(err) {
		return &ConflictError{Resource: resource, AggregateID: id, Version: version, Cause: err}
	}
	return fmt.Errorf("mongo %s for aggregate %s at version %d: %w", resource, id, version, err)
}
