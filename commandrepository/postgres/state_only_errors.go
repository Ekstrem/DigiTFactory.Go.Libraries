package postgres

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var (
	// ErrUnsupported identifies event-history and snapshot operations that a
	// StateOnlyRepository cannot implement honestly.
	ErrUnsupported = errors.New("operation not supported by StateOnly strategy")

	// ErrFullStateRequired identifies an attempt to persist an event diff through
	// StateOnlyRepository.SaveEvent. Use SaveState with full aggregate JSON.
	ErrFullStateRequired = errors.New("full aggregate state JSON required")

	// ErrStateNotFound identifies an absent current aggregate state.
	ErrStateNotFound = errors.New("aggregate state not found")

	// ErrInvalidState identifies malformed full aggregate JSON or a stored JSON
	// value that cannot be proven to be a StateOnly full-state document.
	ErrInvalidState = errors.New("invalid full aggregate state")

	// ErrStateVersionNotAdvanced identifies a save whose new version is not
	// greater than expectedVersion. Version zero is reserved for an absent state.
	ErrStateVersionNotAdvanced = errors.New("new aggregate state version must be greater than expected version")
)

// StateNotFoundError reports the aggregate ID for which no current state exists.
type StateNotFoundError struct {
	ID uuid.UUID
}

func (e *StateNotFoundError) Error() string {
	if e == nil {
		return ErrStateNotFound.Error()
	}
	return fmt.Sprintf("%v: aggregate %s", ErrStateNotFound, e.ID)
}

// Unwrap makes every StateNotFoundError match ErrStateNotFound with errors.Is.
func (e *StateNotFoundError) Unwrap() error { return ErrStateNotFound }

// InvalidStateError describes full-state validation or decoding failure.
// Reason deliberately describes the problem without echoing aggregate JSON.
type InvalidStateError struct {
	ID      uuid.UUID
	Version int64
	Reason  string
}

func (e *InvalidStateError) Error() string {
	if e == nil {
		return ErrInvalidState.Error()
	}
	if e.Reason == "" {
		return fmt.Sprintf("%v for aggregate %s at version %d", ErrInvalidState, e.ID, e.Version)
	}
	return fmt.Sprintf("%v for aggregate %s at version %d: %s", ErrInvalidState, e.ID, e.Version, e.Reason)
}

// Unwrap makes every InvalidStateError match ErrInvalidState with errors.Is.
func (e *InvalidStateError) Unwrap() error { return ErrInvalidState }
