package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// FullEventSourcingRepository — стратегия Full Event Sourcing.
// Все события сохраняются, агрегат восстанавливается из полного стрима.
type FullEventSourcingRepository struct {
	pool   *pgxpool.Pool
	opts   Options
	logger *slog.Logger
}

// NewFullEventSourcingRepository создаёт репозиторий Full Event Sourcing.
func NewFullEventSourcingRepository(pool *pgxpool.Pool, opts Options, logger *slog.Logger) *FullEventSourcingRepository {
	return &FullEventSourcingRepository{pool: pool, opts: opts, logger: logger}
}

// GetByID получает все события агрегата, отсортированные по версии.
func (r *FullEventSourcingRepository) GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventEntry, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("get events by id: %w", err)
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 ORDER BY %s`,
		names.domainEventColumns, names.domainEvents, names.id, names.version)

	rows, err := r.pool.Query(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("get events by id: %w", err)
	}
	defer rows.Close()

	entries, err := scanDomainEventRows(rows)
	if err != nil {
		return nil, fmt.Errorf("get events by id: %w", err)
	}
	r.logger.Debug("FullES: found events", "aggregateId", id, "count", len(entries))
	return entries, nil
}

// GetByIDThroughVersion gets ordered history with version <= the supplied
// resulting version. Unlike GetByIDAndVersion, this is a history replay query.
func (r *FullEventSourcingRepository) GetByIDThroughVersion(ctx context.Context, id uuid.UUID, version int64) ([]DomainEventEntry, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("get event history: %w", err)
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 AND %s <= $2 ORDER BY %s`,
		names.domainEventColumns, names.domainEvents, names.id, names.version, names.version)

	rows, err := r.pool.Query(ctx, query, id, version)
	if err != nil {
		return nil, fmt.Errorf("get event history: %w", err)
	}
	defer rows.Close()
	entries, err := scanDomainEventRows(rows)
	if err != nil {
		return nil, fmt.Errorf("get event history: %w", err)
	}
	return entries, nil
}

// GetByIDAndVersion получает событие по идентификатору и версии.
// The predicate remains exact (version = $2) for source and behavior compatibility.
func (r *FullEventSourcingRepository) GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (*DomainEventEntry, error) {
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
// If legacy data contains duplicates, the lowest (version, id) is deterministic.
func (r *FullEventSourcingRepository) GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventEntry, error) {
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

// SaveEvent сохраняет событие в Event Store.
func (r *FullEventSourcingRepository) SaveEvent(ctx context.Context, entry *DomainEventEntry) error {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return fmt.Errorf("save event: %w", err)
	}
	if err := prepareEventForSave(entry); err != nil {
		return fmt.Errorf("save event: %w", err)
	}
	if err := insertDomainEvent(ctx, r.pool, names, entry); err != nil {
		return fmt.Errorf("save event: %w", err)
	}

	r.logger.Info("FullES: event saved", "aggregateId", entry.ID, "version", entry.Version)
	return nil
}

// SaveEventExpected atomically checks the current MAX(version) and appends.
// A mismatch returns *VersionConflictError matching ErrVersionConflict.
func (r *FullEventSourcingRepository) SaveEventExpected(ctx context.Context, entry *DomainEventEntry, expectedVersion int64) error {
	if err := saveEventExpected(ctx, r.pool, r.opts, entry, expectedVersion); err != nil {
		return err
	}
	r.logger.Info("FullES: expected-version event saved", "aggregateId", entry.ID, "version", entry.Version, "expectedVersion", expectedVersion)
	return nil
}

// SaveSnapshot — не используется в стратегии FullEventSourcing.
func (r *FullEventSourcingRepository) SaveSnapshot(_ context.Context, _ uuid.UUID, _ int64, _ string) error {
	r.logger.Warn("FullES: SaveSnapshot called but not used in FullEventSourcing strategy")
	return nil
}

// GetEventCount возвращает количество событий для агрегата.
func (r *FullEventSourcingRepository) GetEventCount(ctx context.Context, id uuid.UUID) (int, error) {
	names, err := r.opts.eventStoreNames()
	if err != nil {
		return 0, fmt.Errorf("count events: %w", err)
	}
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = $1`, names.domainEvents, names.id)
	var count int
	err = r.pool.QueryRow(ctx, query, id).Scan(&count)
	return count, err
}
