package postgres

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SnapshotRepository — стратегия SnapshotAfterN.
// Каждые N событий сохраняется snapshot, при чтении: snapshot + события после.
// Raw Get* methods retain their event-oriented behavior. Use
// SnapshotAggregateModelRepository to decode a snapshot and replay its tail.
type SnapshotRepository struct {
	pool   *pgxpool.Pool
	opts   Options
	logger *slog.Logger
}

// NewSnapshotRepository создаёт репозиторий со стратегией SnapshotAfterN.
func NewSnapshotRepository(pool *pgxpool.Pool, opts Options, logger *slog.Logger) *SnapshotRepository {
	return &SnapshotRepository{pool: pool, opts: opts, logger: logger}
}

// GetByID получает все события агрегата начиная с последнего snapshot.
// The result is a raw tail, not a complete history when a snapshot exists.
func (r *SnapshotRepository) GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventEntry, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("get events after snapshot: %w", err)
	}
	snapshotQuery := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 ORDER BY %s DESC LIMIT 1`,
		names.version, names.snapshots, names.id, names.version)
	var snapshotVersion int64
	err = r.pool.QueryRow(ctx, snapshotQuery, id).Scan(&snapshotVersion)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("get latest snapshot: %w", err)
		}
		snapshotVersion = 0 // Нет snapshot, читаем с начала (legacy positive versions).
	}

	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 AND %s > $2 ORDER BY %s`,
		names.domainEventColumns, names.domainEvents, names.id, names.version, names.version)
	rows, err := r.pool.Query(ctx, query, id, snapshotVersion)
	if err != nil {
		return nil, fmt.Errorf("get events after snapshot: %w", err)
	}
	defer rows.Close()
	entries, err := scanDomainEventRows(rows)
	if err != nil {
		return nil, fmt.Errorf("get events after snapshot: %w", err)
	}
	return entries, nil
}

// GetByIDAndVersion получает событие по идентификатору и версии.
// This remains an exact raw-event lookup, not historical model rehydration.
func (r *SnapshotRepository) GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (*DomainEventEntry, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("get event by id and version: %w", err)
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 AND %s = $2`,
		names.domainEventColumns, names.domainEvents, names.id, names.version)
	entry, err := scanDomainEvent(r.pool.QueryRow(ctx, query, id, version))
	if err != nil {
		return nil, fmt.Errorf("get event by id and version: %w", err)
	}
	return &entry, nil
}

// GetByCorrelationToken получает событие по маркеру корреляции.
func (r *SnapshotRepository) GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventEntry, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("get event by correlation token: %w", err)
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 ORDER BY %s, %s LIMIT 1`,
		names.domainEventColumns, names.domainEvents, names.correlationToken, names.version, names.id)
	entry, err := scanDomainEvent(r.pool.QueryRow(ctx, query, correlationToken))
	if err != nil {
		return nil, fmt.Errorf("get event by correlation token: %w", err)
	}
	return &entry, nil
}

// SaveEvent appends without an optimistic expected-version check. It preserves
// the legacy raw API for non-snapshot ordinals, but rolls back with
// ErrSnapshotStateRequired rather than silently skipping every Nth snapshot.
// New SnapshotAfterN writers should normally use SaveEventWithStateExpected.
func (r *SnapshotRepository) SaveEvent(ctx context.Context, entry *DomainEventEntry) error {
	return r.saveEvent(ctx, entry, nil, "")
}

// SaveEventExpected atomically checks MAX(version), appends, and enforces the
// SnapshotAfterN policy. On every Nth stream ordinal it rolls back with
// ErrSnapshotStateRequired because this legacy method has no full-state input.
func (r *SnapshotRepository) SaveEventExpected(ctx context.Context, entry *DomainEventEntry, expectedVersion int64) error {
	return r.saveEvent(ctx, entry, &expectedVersion, "")
}

// SaveEventWithStateExpected atomically locks one aggregate stream, checks its
// expected MAX(version), appends entry, and on every Nth stream ordinal stores
// fullAggregateJSON as the snapshot at entry.Version. The JSON must describe
// the state AFTER applying entry; domain correctness of that state is owned by
// the caller. Non-Nth appends do not require or persist fullAggregateJSON.
func (r *SnapshotRepository) SaveEventWithStateExpected(ctx context.Context, entry *DomainEventEntry, expectedVersion int64, fullAggregateJSON string) error {
	return r.saveEvent(ctx, entry, &expectedVersion, fullAggregateJSON)
}

func (r *SnapshotRepository) saveEvent(ctx context.Context, entry *DomainEventEntry, expectedVersion *int64, fullAggregateJSON string) error {
	if entry == nil {
		return errors.New("save snapshot-strategy event: domain event entry is nil")
	}
	if r.opts.SnapshotInterval <= 0 {
		return fmt.Errorf("save snapshot-strategy event: SnapshotInterval must be positive, got %d", r.opts.SnapshotInterval)
	}
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return fmt.Errorf("save snapshot-strategy event: %w", err)
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin snapshot-strategy append: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The lock, expected-version check, event insert, ordinal calculation and
	// snapshot insert share one transaction. COUNT is used only for the Nth-event
	// ordinal; event versions are always caller-supplied and guarded by MAX.
	lockKey := int64(binary.BigEndian.Uint64(entry.ID[:8]))
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return fmt.Errorf("lock snapshot-strategy event stream: %w", err)
	}
	if expectedVersion != nil {
		currentVersionQuery := fmt.Sprintf(`SELECT COALESCE(MAX(%s), 0) FROM %s WHERE %s = $1`,
			names.version, names.domainEvents, names.id)
		var actualVersion int64
		if err := tx.QueryRow(ctx, currentVersionQuery, entry.ID).Scan(&actualVersion); err != nil {
			return fmt.Errorf("read current snapshot-strategy stream version: %w", err)
		}
		if actualVersion != *expectedVersion {
			return &VersionConflictError{ID: entry.ID, ExpectedVersion: *expectedVersion, ActualVersion: actualVersion}
		}
	}

	if err := prepareEventForSave(entry); err != nil {
		return fmt.Errorf("save snapshot-strategy event: %w", err)
	}
	if err := insertDomainEvent(ctx, tx, names, entry); err != nil {
		return fmt.Errorf("insert snapshot-strategy event: %w", err)
	}

	ordinalQuery := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = $1`, names.domainEvents, names.id)
	var ordinal int64
	if err := tx.QueryRow(ctx, ordinalQuery, entry.ID).Scan(&ordinal); err != nil {
		return fmt.Errorf("read snapshot-strategy stream ordinal: %w", err)
	}
	if ordinal%int64(r.opts.SnapshotInterval) == 0 {
		if strings.TrimSpace(fullAggregateJSON) == "" {
			return &SnapshotStateRequiredError{ID: entry.ID, Version: entry.Version, Interval: r.opts.SnapshotInterval}
		}
		if err := saveSnapshot(ctx, tx, names, entry.ID, entry.Version, fullAggregateJSON); err != nil {
			return fmt.Errorf("create automatic snapshot at stream ordinal %d: %w", ordinal, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit snapshot-strategy append: %w", err)
	}
	r.logger.Info("Snapshot: event saved", "aggregateId", entry.ID, "version", entry.Version, "streamOrdinal", ordinal)
	return nil
}

// SaveSnapshot validates and saves a complete JSON object. Repeating the same
// JSONB value for (ID, Version) is idempotent and preserves CreatedAt. A
// different payload returns ErrSnapshotConflict instead of overwriting it.
func (r *SnapshotRepository) SaveSnapshot(ctx context.Context, id uuid.UUID, version int64, aggregateJSON string) error {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return fmt.Errorf("save snapshot: %w", err)
	}
	if err := saveSnapshot(ctx, r.pool, names, id, version, aggregateJSON); err != nil {
		return fmt.Errorf("save snapshot: %w", err)
	}
	r.logger.Info("Snapshot saved", "aggregateId", id, "version", version)
	return nil
}

type snapshotExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func saveSnapshot(ctx context.Context, executor snapshotExecutor, names eventStoreNames, id uuid.UUID, version int64, aggregateJSON string) error {
	if err := validateSnapshotJSON(aggregateJSON); err != nil {
		return err
	}
	query := fmt.Sprintf(`INSERT INTO %s (%s, %s, %s, %s)
		VALUES ($1, $2, $3::jsonb, $4)
		ON CONFLICT (%s, %s) DO NOTHING`,
		names.snapshots, names.id, names.version, names.aggregateJSON, names.createdAt,
		names.id, names.version)
	tag, err := executor.Exec(ctx, query, id, version, aggregateJSON, time.Now().UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	compareQuery := fmt.Sprintf(`SELECT %s = $3::jsonb FROM %s WHERE %s = $1 AND %s = $2`,
		names.aggregateJSON, names.snapshots, names.id, names.version)
	var samePayload bool
	if err := executor.QueryRow(ctx, compareQuery, id, version, aggregateJSON).Scan(&samePayload); err != nil {
		return fmt.Errorf("read conflicting snapshot: %w", err)
	}
	if !samePayload {
		return &SnapshotConflictError{ID: id, Version: version}
	}
	return nil
}

// GetLatestSnapshot returns the newest snapshot, or (nil, nil) when none exists.
func (r *SnapshotRepository) GetLatestSnapshot(ctx context.Context, id uuid.UUID) (*SnapshotRecord, error) {
	return r.getSnapshot(ctx, id, nil)
}

// GetSnapshotThroughVersion returns the newest snapshot at or below version,
// or (nil, nil) when none exists in that inclusive range.
func (r *SnapshotRepository) GetSnapshotThroughVersion(ctx context.Context, id uuid.UUID, version int64) (*SnapshotRecord, error) {
	return r.getSnapshot(ctx, id, &version)
}

func (r *SnapshotRepository) getSnapshot(ctx context.Context, id uuid.UUID, throughVersion *int64) (*SnapshotRecord, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("get snapshot: %w", err)
	}
	query := fmt.Sprintf(`SELECT %s, %s, %s, %s FROM %s WHERE %s = $1`,
		names.id, names.version, names.aggregateJSON, names.createdAt, names.snapshots, names.id)
	args := []any{id}
	if throughVersion != nil {
		query += fmt.Sprintf(` AND %s <= $2`, names.version)
		args = append(args, *throughVersion)
	}
	query += fmt.Sprintf(` ORDER BY %s DESC LIMIT 1`, names.version)

	var record SnapshotRecord
	err = r.pool.QueryRow(ctx, query, args...).Scan(&record.ID, &record.Version, &record.AggregateJSON, &record.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get snapshot: %w", err)
	}
	record.CreatedAt = record.CreatedAt.UTC()
	return &record, nil
}

// GetLatestSnapshotReplay returns the latest snapshot and only strictly later
// events. With no snapshot it returns the complete raw stream and a nil snapshot.
func (r *SnapshotRepository) GetLatestSnapshotReplay(ctx context.Context, id uuid.UUID) (SnapshotReplay, error) {
	snapshot, err := r.GetLatestSnapshot(ctx, id)
	if err != nil {
		return SnapshotReplay{}, err
	}
	return r.getSnapshotReplay(ctx, id, snapshot, nil)
}

// GetSnapshotReplayThroughVersion returns the latest snapshot <= version and
// events in (snapshot.Version, version]. With no eligible snapshot, all events
// <= version are returned and Snapshot is nil.
func (r *SnapshotRepository) GetSnapshotReplayThroughVersion(ctx context.Context, id uuid.UUID, version int64) (SnapshotReplay, error) {
	snapshot, err := r.GetSnapshotThroughVersion(ctx, id, version)
	if err != nil {
		return SnapshotReplay{}, err
	}
	return r.getSnapshotReplay(ctx, id, snapshot, &version)
}

func (r *SnapshotRepository) getSnapshotReplay(ctx context.Context, id uuid.UUID, snapshot *SnapshotRecord, throughVersion *int64) (SnapshotReplay, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return SnapshotReplay{}, fmt.Errorf("get snapshot replay: %w", err)
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1`, names.domainEventColumns, names.domainEvents, names.id)
	args := []any{id}
	if snapshot != nil {
		args = append(args, snapshot.Version)
		query += fmt.Sprintf(` AND %s > $%d`, names.version, len(args))
	}
	if throughVersion != nil {
		args = append(args, *throughVersion)
		query += fmt.Sprintf(` AND %s <= $%d`, names.version, len(args))
	}
	query += fmt.Sprintf(` ORDER BY %s`, names.version)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return SnapshotReplay{}, fmt.Errorf("get snapshot replay tail: %w", err)
	}
	defer rows.Close()
	entries, err := scanDomainEventRows(rows)
	if err != nil {
		return SnapshotReplay{}, fmt.Errorf("get snapshot replay tail: %w", err)
	}
	return SnapshotReplay{Snapshot: snapshot, Tail: entries}, nil
}

// GetEventCount возвращает количество событий для агрегата.
func (r *SnapshotRepository) GetEventCount(ctx context.Context, id uuid.UUID) (int, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return 0, fmt.Errorf("count events: %w", err)
	}
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = $1`, names.domainEvents, names.id)
	var count int
	err = r.pool.QueryRow(ctx, query, id).Scan(&count)
	return count, err
}
