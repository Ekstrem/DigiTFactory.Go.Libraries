package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SnapshotRecord is one immutable full aggregate state at a resulting event
// version. AggregateJSON contains the complete domain object, not an event or a
// patch. CreatedAt is normalized to UTC when read from PostgreSQL.
type SnapshotRecord struct {
	ID            uuid.UUID `db:"id" json:"id"`
	Version       int64     `db:"version" json:"version"`
	AggregateJSON string    `db:"aggregate_json" json:"aggregateJson"`
	CreatedAt     time.Time `db:"created_at" json:"createdAt"`
}

// SnapshotReplay explicitly separates decoded full state input from the raw
// events that must be applied after it. Tail is strictly after Snapshot.Version
// (and at or below a requested historical version when one was supplied).
type SnapshotReplay struct {
	Snapshot *SnapshotRecord
	Tail     []DomainEventEntry
}

// SnapshotReplayReader supplies snapshot-plus-tail histories rather than
// ambiguous raw tails. SnapshotRepository implements this interface.
type SnapshotReplayReader interface {
	GetLatestSnapshotReplay(ctx context.Context, id uuid.UUID) (SnapshotReplay, error)
	GetSnapshotReplayThroughVersion(ctx context.Context, id uuid.UUID, version int64) (SnapshotReplay, error)
	GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventEntry, error)
}

// DecodeSnapshotFunc decodes one complete domain snapshot. Domain JSON shape,
// invariants, and defaults belong to this callback, not to this package.
type DecodeSnapshotFunc[T any] func(snapshot SnapshotRecord) (T, error)

// SnapshotRehydrator decodes a full snapshot when present and applies only its
// strictly later tail. Without a snapshot it delegates full-stream replay to
// the existing Rehydrator, starting at the explicit Empty callback.
type SnapshotRehydrator[T any] struct {
	decodeSnapshot DecodeSnapshotFunc[T]
	rehydrator     *Rehydrator[T]
}

// NewSnapshotRehydrator validates and fixes all domain callbacks at
// construction. No callback or model instance is shared between calls.
func NewSnapshotRehydrator[T any](empty EmptyFunc[T], decodeSnapshot DecodeSnapshotFunc[T], apply ApplyFunc[T]) (*SnapshotRehydrator[T], error) {
	if decodeSnapshot == nil {
		return nil, errors.New("snapshot rehydrator DecodeSnapshot callback is nil")
	}
	rehydrator, err := NewRehydrator(empty, apply)
	if err != nil {
		return nil, fmt.Errorf("snapshot rehydrator: %w", err)
	}
	return &SnapshotRehydrator[T]{decodeSnapshot: decodeSnapshot, rehydrator: rehydrator}, nil
}

// Rehydrate constructs call-local state. It never calls Empty when a snapshot
// exists, never reapplies events at or before the snapshot, and sorts a copy of
// the tail so caller-owned ordering is unchanged. Callback errors retain their
// identity through errors.Is/errors.As.
func (r *SnapshotRehydrator[T]) Rehydrate(id uuid.UUID, replay SnapshotReplay) (T, error) {
	var zero T
	if r == nil || r.rehydrator == nil || r.decodeSnapshot == nil {
		return zero, errors.New("snapshot rehydrator is not initialized")
	}
	if replay.Snapshot == nil {
		state, err := r.rehydrator.Rehydrate(id, replay.Tail)
		if err != nil {
			return zero, fmt.Errorf("rehydrate without snapshot: %w", err)
		}
		return state, nil
	}

	snapshot := *replay.Snapshot
	if snapshot.ID != id {
		return zero, fmt.Errorf("snapshot aggregate ID %s does not match requested ID %s", snapshot.ID, id)
	}
	ordered := append([]DomainEventEntry(nil), replay.Tail...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Version < ordered[j].Version })
	for _, entry := range ordered {
		if entry.Version <= snapshot.Version {
			return zero, fmt.Errorf("snapshot replay tail event version %d is not strictly later than snapshot version %d", entry.Version, snapshot.Version)
		}
	}

	state, err := r.decodeSnapshot(snapshot)
	if err != nil {
		return zero, fmt.Errorf("decode snapshot for aggregate %s at version %d: %w", id, snapshot.Version, err)
	}
	for _, entry := range ordered {
		state, err = r.rehydrator.apply(state, entry)
		if err != nil {
			return zero, fmt.Errorf("apply post-snapshot event at version %d for aggregate %s: %w", entry.Version, id, err)
		}
	}
	return state, nil
}

// SnapshotAggregateModelRepository adapts snapshot-plus-tail reads to the
// seedworks AnemicModelRepository contract without imposing a domain model.
type SnapshotAggregateModelRepository[T any] struct {
	reader     SnapshotReplayReader
	rehydrator *SnapshotRehydrator[T]
}

// NewSnapshotAggregateModelRepository constructs a read-only model repository.
// The reader and callbacks must be safe for the caller's intended concurrency;
// this adapter adds no mutable shared state.
func NewSnapshotAggregateModelRepository[T any](reader SnapshotReplayReader, rehydrator *SnapshotRehydrator[T]) *SnapshotAggregateModelRepository[T] {
	return &SnapshotAggregateModelRepository[T]{reader: reader, rehydrator: rehydrator}
}

// GetByID returns a one-item list containing the latest model. A snapshot with
// no tail is sufficient. If both snapshot and events are absent, it returns a
// typed AggregateNotFoundError rather than a fabricated Empty model.
func (r *SnapshotAggregateModelRepository[T]) GetByID(ctx context.Context, id uuid.UUID) ([]T, error) {
	replay, err := r.reader.GetLatestSnapshotReplay(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &AggregateNotFoundError{ID: id}
		}
		return nil, fmt.Errorf("read latest snapshot replay for aggregate %s: %w", id, err)
	}
	if replay.Snapshot == nil && len(replay.Tail) == 0 {
		return nil, &AggregateNotFoundError{ID: id}
	}
	model, err := r.rehydrator.Rehydrate(id, replay)
	if err != nil {
		return nil, fmt.Errorf("rehydrate latest snapshot aggregate %s: %w", id, err)
	}
	return []T{model}, nil
}

// GetByIDAndVersion returns historical state at the inclusive requested
// version using the newest eligible snapshot and only its later events.
func (r *SnapshotAggregateModelRepository[T]) GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (T, error) {
	return r.getThroughVersion(ctx, id, version, uuid.Nil)
}

// GetByCorrelationToken replays the matched event's aggregate through that
// event's resulting version, not through the aggregate's latest version.
func (r *SnapshotAggregateModelRepository[T]) GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (T, error) {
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
	return r.getThroughVersion(ctx, matched.ID, matched.Version, correlationToken)
}

func (r *SnapshotAggregateModelRepository[T]) getThroughVersion(ctx context.Context, id uuid.UUID, version int64, correlationToken uuid.UUID) (T, error) {
	var zero T
	replay, err := r.reader.GetSnapshotReplayThroughVersion(ctx, id, version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return zero, &AggregateNotFoundError{ID: id, Version: version, CorrelationToken: correlationToken}
		}
		return zero, fmt.Errorf("read snapshot replay for aggregate %s through version %d: %w", id, version, err)
	}
	if replay.Snapshot == nil && len(replay.Tail) == 0 {
		return zero, &AggregateNotFoundError{ID: id, Version: version, CorrelationToken: correlationToken}
	}
	model, err := r.rehydrator.Rehydrate(id, replay)
	if err != nil {
		return zero, fmt.Errorf("rehydrate snapshot aggregate %s through version %d: %w", id, version, err)
	}
	return model, nil
}

// ErrInvalidSnapshotJSON identifies malformed JSON and valid JSON values that
// are not complete objects (for example null, arrays, strings, or numbers).
var ErrInvalidSnapshotJSON = errors.New("invalid snapshot JSON object")

func validateSnapshotJSON(aggregateJSON string) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(aggregateJSON), &object); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidSnapshotJSON, err)
	}
	if object == nil {
		return fmt.Errorf("%w: expected a non-null JSON object", ErrInvalidSnapshotJSON)
	}
	return nil
}

// ErrSnapshotConflict identifies an attempt to replace an existing snapshot at
// the same (ID, Version) with a different JSONB payload.
var ErrSnapshotConflict = errors.New("snapshot payload conflict")

// SnapshotConflictError describes the immutable snapshot key in conflict.
type SnapshotConflictError struct {
	ID      uuid.UUID
	Version int64
}

func (e *SnapshotConflictError) Error() string {
	if e == nil {
		return ErrSnapshotConflict.Error()
	}
	return fmt.Sprintf("%v for aggregate %s at version %d", ErrSnapshotConflict, e.ID, e.Version)
}

// Unwrap makes SnapshotConflictError match ErrSnapshotConflict.
func (e *SnapshotConflictError) Unwrap() error { return ErrSnapshotConflict }

// ErrSnapshotStateRequired identifies a rolled-back Nth-event append for which
// the legacy SaveEvent/SaveEventExpected API could not supply full state.
var ErrSnapshotStateRequired = errors.New("full aggregate state required for automatic snapshot")

// SnapshotStateRequiredError describes the automatic snapshot that was not
// allowed to be skipped. The event insert is rolled back with this error.
type SnapshotStateRequiredError struct {
	ID       uuid.UUID
	Version  int64
	Interval int
}

func (e *SnapshotStateRequiredError) Error() string {
	if e == nil {
		return ErrSnapshotStateRequired.Error()
	}
	return fmt.Sprintf("%v for aggregate %s at version %d (SnapshotInterval %d)", ErrSnapshotStateRequired, e.ID, e.Version, e.Interval)
}

// Unwrap makes SnapshotStateRequiredError match ErrSnapshotStateRequired.
func (e *SnapshotStateRequiredError) Unwrap() error { return ErrSnapshotStateRequired }
