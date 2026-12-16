package postgres

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	stateOnlyFormatField   = "_dtf_state_only"
	stateOnlyStateField    = "state"
	stateOnlyFormatVersion = "full-aggregate-v1"
)

// StateStore is the additive current-state capability of StateOnlyRepository.
// AggregateJSON contains the complete aggregate, never an event diff.
type StateStore interface {
	// SaveState atomically verifies expectedVersion and stores entry.Version as
	// the new version. Expected version zero means that no state exists. The new
	// version must be greater than expectedVersion. UpdatedAt is set to UTC now.
	SaveState(ctx context.Context, entry *AggregateStateEntry, expectedVersion int64) error

	// LoadState returns the complete current aggregate state or a typed
	// StateNotFoundError. Legacy/unmarked JSON is rejected with InvalidStateError.
	LoadState(ctx context.Context, id uuid.UUID) (*AggregateStateEntry, error)
}

// StateOnlyRepository — стратегия StateOnly.
// Каждый раз сохраняется агрегат целиком (без истории событий).
type StateOnlyRepository struct {
	pool   *pgxpool.Pool
	opts   Options
	logger *slog.Logger
}

// NewStateOnlyRepository создаёт репозиторий со стратегией StateOnly.
func NewStateOnlyRepository(pool *pgxpool.Pool, opts Options, logger *slog.Logger) *StateOnlyRepository {
	return &StateOnlyRepository{pool: pool, opts: opts, logger: logger}
}

// GetByID is unsupported: StateOnly stores current state, not event history.
func (r *StateOnlyRepository) GetByID(_ context.Context, _ uuid.UUID) ([]DomainEventEntry, error) {
	return nil, fmt.Errorf("StateOnly GetByID: %w; use LoadState", ErrUnsupported)
}

// GetByIDAndVersion is unsupported: StateOnly has no historical event lookup.
func (r *StateOnlyRepository) GetByIDAndVersion(_ context.Context, _ uuid.UUID, _ int64) (*DomainEventEntry, error) {
	return nil, fmt.Errorf("StateOnly GetByIDAndVersion: %w; use LoadState", ErrUnsupported)
}

// GetByCorrelationToken is unsupported: StateOnly does not store correlation history.
func (r *StateOnlyRepository) GetByCorrelationToken(_ context.Context, _ uuid.UUID) (*DomainEventEntry, error) {
	return nil, fmt.Errorf("StateOnly GetByCorrelationToken: %w", ErrUnsupported)
}

// SaveEvent never writes ChangedValueObjectsJSON as though it were full state.
func (r *StateOnlyRepository) SaveEvent(_ context.Context, _ *DomainEventEntry) error {
	return fmt.Errorf("StateOnly SaveEvent: %w: %w; use SaveState with AggregateStateEntry.AggregateJSON", ErrUnsupported, ErrFullStateRequired)
}

// SaveState atomically checks and advances the current aggregate version. A
// transaction-scoped advisory lock serializes creates and updates for one ID;
// existing rows are additionally locked with FOR UPDATE. A version mismatch
// returns *VersionConflictError matching ErrVersionConflict.
func (r *StateOnlyRepository) SaveState(ctx context.Context, entry *AggregateStateEntry, expectedVersion int64) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save aggregate state: %w", err)
	}
	if entry == nil {
		return &InvalidStateError{Reason: "state entry is nil"}
	}
	if expectedVersion < 0 {
		return &InvalidStateError{ID: entry.ID, Version: entry.Version, Reason: "expected version cannot be negative"}
	}
	if entry.Version <= expectedVersion {
		return fmt.Errorf("save aggregate state for %s: %w (expected %d, new %d)",
			entry.ID, ErrStateVersionNotAdvanced, expectedVersion, entry.Version)
	}
	storedJSON, err := encodeStateOnlyDocument(entry)
	if err != nil {
		return fmt.Errorf("save aggregate state: %w", err)
	}
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return fmt.Errorf("save aggregate state: %w", err)
	}
	if r.pool == nil {
		return errors.New("save aggregate state: PostgreSQL pool is nil")
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin aggregate state save: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	// A UUID maps to one bigint advisory lock key. Collisions can only add
	// serialization; the aggregate ID remains part of every state predicate.
	lockKey := int64(binary.BigEndian.Uint64(entry.ID[:8]))
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return fmt.Errorf("lock aggregate state: %w", err)
	}

	currentVersionQuery := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 FOR UPDATE`,
		names.version, names.aggregateStates, names.id)
	var actualVersion int64
	exists := true
	if err := tx.QueryRow(ctx, currentVersionQuery, entry.ID).Scan(&actualVersion); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read current aggregate state version: %w", err)
		}
		exists = false
		actualVersion = 0
	}
	if actualVersion != expectedVersion {
		return &VersionConflictError{
			ID:              entry.ID,
			ExpectedVersion: expectedVersion,
			ActualVersion:   actualVersion,
		}
	}

	updatedAt := time.Now().UTC()
	if exists {
		query := fmt.Sprintf(`UPDATE %s SET %s = $2, %s = $3::jsonb, %s = $4
			WHERE %s = $1 AND %s = $5`,
			names.aggregateStates, names.version, names.aggregateJSON, names.updatedAt,
			names.id, names.version)
		tag, err := tx.Exec(ctx, query, entry.ID, entry.Version, string(storedJSON), updatedAt, expectedVersion)
		if err != nil {
			return fmt.Errorf("update aggregate state with expected version: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("update aggregate state with expected version: affected %d rows, want 1", tag.RowsAffected())
		}
	} else {
		query := fmt.Sprintf(`INSERT INTO %s (%s, %s, %s, %s) VALUES ($1, $2, $3::jsonb, $4)`,
			names.aggregateStates, names.id, names.version, names.aggregateJSON, names.updatedAt)
		tag, err := tx.Exec(ctx, query, entry.ID, entry.Version, string(storedJSON), updatedAt)
		if err != nil {
			return fmt.Errorf("insert aggregate state with expected version: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("insert aggregate state with expected version: affected %d rows, want 1", tag.RowsAffected())
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit aggregate state save: %w", err)
	}
	entry.UpdatedAt = updatedAt
	if r.logger != nil {
		r.logger.Info("StateOnly: full state saved", "aggregateId", entry.ID, "version", entry.Version, "expectedVersion", expectedVersion)
	}
	return nil
}

// LoadState returns the current full aggregate JSON. Stored values use a
// versioned envelope in the existing JSONB column so legacy event diffs and
// other unmarked JSON cannot be misreported as verified full aggregate state.
func (r *StateOnlyRepository) LoadState(ctx context.Context, id uuid.UUID) (*AggregateStateEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("load aggregate state: %w", err)
	}
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("load aggregate state: %w", err)
	}
	if r.pool == nil {
		return nil, errors.New("load aggregate state: PostgreSQL pool is nil")
	}
	query := fmt.Sprintf(`SELECT %s, %s, %s, %s FROM %s WHERE %s = $1`,
		names.id, names.version, names.aggregateJSON, names.updatedAt, names.aggregateStates, names.id)

	entry := &AggregateStateEntry{}
	var storedJSON []byte
	if err := r.pool.QueryRow(ctx, query, id).Scan(&entry.ID, &entry.Version, &storedJSON, &entry.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &StateNotFoundError{ID: id}
		}
		return nil, fmt.Errorf("load aggregate state: %w", err)
	}
	entry.UpdatedAt = entry.UpdatedAt.UTC()
	aggregateJSON, err := decodeStateOnlyDocument(entry.ID, entry.Version, storedJSON)
	if err != nil {
		return nil, fmt.Errorf("load aggregate state: %w", err)
	}
	entry.AggregateJSON = aggregateJSON
	return entry, nil
}

// SaveSnapshot is unsupported by StateOnly; SnapshotAfterN is a separate strategy.
func (r *StateOnlyRepository) SaveSnapshot(_ context.Context, _ uuid.UUID, _ int64, _ string) error {
	return fmt.Errorf("StateOnly SaveSnapshot: %w", ErrUnsupported)
}

// GetEventCount is unsupported because current-state row count is not event count.
func (r *StateOnlyRepository) GetEventCount(_ context.Context, _ uuid.UUID) (int, error) {
	return 0, fmt.Errorf("StateOnly GetEventCount: %w", ErrUnsupported)
}

type stateOnlyDocument struct {
	Format string          `json:"_dtf_state_only"`
	State  json.RawMessage `json:"state"`
}

func encodeStateOnlyDocument(entry *AggregateStateEntry) ([]byte, error) {
	if entry == nil {
		return nil, &InvalidStateError{Reason: "state entry is nil"}
	}
	if err := validateFullAggregateJSON(entry.AggregateJSON); err != nil {
		return nil, &InvalidStateError{ID: entry.ID, Version: entry.Version, Reason: err.Error()}
	}
	encoded, err := json.Marshal(stateOnlyDocument{Format: stateOnlyFormatVersion, State: json.RawMessage(entry.AggregateJSON)})
	if err != nil {
		return nil, &InvalidStateError{ID: entry.ID, Version: entry.Version, Reason: "encode full-state envelope: " + err.Error()}
	}
	return encoded, nil
}

func decodeStateOnlyDocument(id uuid.UUID, version int64, storedJSON []byte) (string, error) {
	invalid := func(reason string) (string, error) {
		return "", &InvalidStateError{ID: id, Version: version, Reason: reason}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(storedJSON, &fields); err != nil {
		return invalid("decode full-state envelope: " + err.Error())
	}
	formatJSON, hasFormat := fields[stateOnlyFormatField]
	aggregateJSON, hasState := fields[stateOnlyStateField]
	if len(fields) != 2 || !hasFormat || !hasState {
		return invalid("stored JSON is an unmarked legacy/diff value or has an invalid full-state envelope")
	}
	var format string
	if err := json.Unmarshal(formatJSON, &format); err != nil || format != stateOnlyFormatVersion {
		return invalid("unsupported or malformed full-state envelope format")
	}
	if err := validateFullAggregateJSON(string(aggregateJSON)); err != nil {
		return invalid("invalid full-state payload: " + err.Error())
	}
	return string(aggregateJSON), nil
}

func validateFullAggregateJSON(aggregateJSON string) error {
	trimmed := bytes.TrimSpace([]byte(aggregateJSON))
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return errors.New("aggregate JSON must contain one valid JSON value")
	}
	if trimmed[0] != '{' {
		return errors.New("full aggregate JSON must be an object")
	}
	return nil
}
