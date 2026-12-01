package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EventReader is the read-only event-stream capability required for
// rehydration. FullEventSourcingRepository satisfies this interface.
type EventReader interface {
	GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventEntry, error)
	GetByIDThroughVersion(ctx context.Context, id uuid.UUID, version int64) ([]DomainEventEntry, error)
	GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventEntry, error)
}

// EmptyFunc creates a fresh model for id before any events are applied.
// Implementations must not return state shared with another rehydration.
type EmptyFunc[T any] func(id uuid.UUID) (T, error)

// ApplyFunc applies one event entry to state and returns the resulting state.
// Domain-specific JSON decoding and change semantics belong in this callback,
// not in the PostgreSQL library.
type ApplyFunc[T any] func(state T, entry DomainEventEntry) (T, error)

// Rehydrator replays raw event entries into a caller-defined model. Its
// callbacks are fixed at construction; replay order and state are call-local.
type Rehydrator[T any] struct {
	empty EmptyFunc[T]
	apply ApplyFunc[T]
}

// NewRehydrator constructs a rehydrator with explicit domain callbacks.
func NewRehydrator[T any](empty EmptyFunc[T], apply ApplyFunc[T]) (*Rehydrator[T], error) {
	if empty == nil {
		return nil, errors.New("rehydrator Empty callback is nil")
	}
	if apply == nil {
		return nil, errors.New("rehydrator Apply callback is nil")
	}
	return &Rehydrator[T]{empty: empty, apply: apply}, nil
}

// Rehydrate applies entries in ascending Version order. It sorts a copy, so
// the caller's slice and its element order are never changed. An empty history
// produces the fresh Empty state. Callback errors retain their identity through
// errors.Is and errors.As.
func (r *Rehydrator[T]) Rehydrate(id uuid.UUID, entries []DomainEventEntry) (T, error) {
	var zero T
	if r == nil || r.empty == nil || r.apply == nil {
		return zero, errors.New("rehydrator is not initialized")
	}

	ordered := append([]DomainEventEntry(nil), entries...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Version < ordered[j].Version
	})

	state, err := r.empty(id)
	if err != nil {
		return zero, fmt.Errorf("create empty state for aggregate %s: %w", id, err)
	}
	for _, entry := range ordered {
		state, err = r.apply(state, entry)
		if err != nil {
			return zero, fmt.Errorf("apply event at version %d for aggregate %s: %w", entry.Version, id, err)
		}
	}
	return state, nil
}

// AggregateModelRepository adapts an EventReader and Rehydrator to the
// seedworks AnemicModelRepository contract without imposing a domain model.
type AggregateModelRepository[T any] struct {
	reader     EventReader
	rehydrator *Rehydrator[T]
}

// NewAggregateModelRepository constructs a read-only aggregate model
// repository. The reader and rehydrator must be non-nil and safe for the
// caller's intended concurrency; the adapter adds no mutable shared state.
func NewAggregateModelRepository[T any](reader EventReader, rehydrator *Rehydrator[T]) *AggregateModelRepository[T] {
	return &AggregateModelRepository[T]{reader: reader, rehydrator: rehydrator}
}

// GetByID returns an empty list for an empty stream, otherwise a one-item list
// containing the model produced by replaying the complete stream.
func (r *AggregateModelRepository[T]) GetByID(ctx context.Context, id uuid.UUID) ([]T, error) {
	entries, err := r.reader.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read event stream for aggregate %s: %w", id, err)
	}
	if len(entries) == 0 {
		return []T{}, nil
	}

	model, err := r.rehydrator.Rehydrate(id, entries)
	if err != nil {
		return nil, fmt.Errorf("rehydrate latest aggregate %s: %w", id, err)
	}
	return []T{model}, nil
}

// GetByIDAndVersion replays history through version (inclusive). If no event
// exists at or below that version, it returns a typed error matching
// ErrAggregateNotFound.
func (r *AggregateModelRepository[T]) GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (T, error) {
	var zero T
	entries, err := r.reader.GetByIDThroughVersion(ctx, id, version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return zero, &AggregateNotFoundError{ID: id, Version: version}
		}
		return zero, fmt.Errorf("read history for aggregate %s through version %d: %w", id, version, err)
	}
	if len(entries) == 0 {
		return zero, &AggregateNotFoundError{ID: id, Version: version}
	}

	model, err := r.rehydrator.Rehydrate(id, entries)
	if err != nil {
		return zero, fmt.Errorf("rehydrate aggregate %s through version %d: %w", id, version, err)
	}
	return model, nil
}

// GetByCorrelationToken locates the matching event, then replays that event's
// stream through its resulting version (inclusive). Thus the returned model is
// the historical state at the correlated command, not necessarily the latest
// state of the aggregate.
func (r *AggregateModelRepository[T]) GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (T, error) {
	var zero T
	matched, err := r.reader.GetByCorrelationToken(ctx, correlationToken)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return zero, &AggregateNotFoundError{CorrelationToken: correlationToken}
		}
		return zero, fmt.Errorf("read event by correlation token %s: %w", correlationToken, err)
	}
	if matched == nil {
		return zero, &AggregateNotFoundError{CorrelationToken: correlationToken}
	}

	entries, err := r.reader.GetByIDThroughVersion(ctx, matched.ID, matched.Version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return zero, &AggregateNotFoundError{ID: matched.ID, Version: matched.Version, CorrelationToken: correlationToken}
		}
		return zero, fmt.Errorf("read history for aggregate %s through correlated version %d: %w", matched.ID, matched.Version, err)
	}
	if len(entries) == 0 {
		return zero, &AggregateNotFoundError{ID: matched.ID, Version: matched.Version, CorrelationToken: correlationToken}
	}

	model, err := r.rehydrator.Rehydrate(matched.ID, entries)
	if err != nil {
		return zero, fmt.Errorf("rehydrate aggregate %s through correlated version %d: %w", matched.ID, matched.Version, err)
	}
	return model, nil
}

// ErrAggregateNotFound identifies an absent requested aggregate history.
// Use errors.Is with this sentinel and errors.As with *AggregateNotFoundError.
var ErrAggregateNotFound = errors.New("aggregate not found")

// AggregateNotFoundError describes the history lookup that found no events.
// Version is the inclusive upper bound; CorrelationToken is set when that path
// initiated the lookup.
type AggregateNotFoundError struct {
	ID               uuid.UUID
	Version          int64
	CorrelationToken uuid.UUID
}

func (e *AggregateNotFoundError) Error() string {
	if e == nil {
		return ErrAggregateNotFound.Error()
	}
	if e.CorrelationToken != uuid.Nil {
		if e.ID != uuid.Nil {
			return fmt.Sprintf("%v: aggregate %s through version %d for correlation token %s", ErrAggregateNotFound, e.ID, e.Version, e.CorrelationToken)
		}
		return fmt.Sprintf("%v: correlation token %s", ErrAggregateNotFound, e.CorrelationToken)
	}
	return fmt.Sprintf("%v: aggregate %s through version %d", ErrAggregateNotFound, e.ID, e.Version)
}

// Unwrap makes every AggregateNotFoundError match ErrAggregateNotFound.
func (e *AggregateNotFoundError) Unwrap() error { return ErrAggregateNotFound }
