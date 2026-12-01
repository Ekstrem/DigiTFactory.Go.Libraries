package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultRebuildBatchSize bounds each read when RebuildConfig.BatchSize is zero.
	DefaultRebuildBatchSize = 500
	// MaxRebuildBatchSize prevents a rebuild from requesting unreasonably large pages.
	MaxRebuildBatchSize = 10000
)

// EventBatchCursor is an exclusive position in deterministic (ID, Version)
// event order. A nil *EventBatchCursor denotes the beginning of the event store.
type EventBatchCursor struct {
	ID      uuid.UUID
	Version int64
}

// BatchEventReader reads at most limit events strictly after after in ascending
// (ID, Version) order. An empty boundedContext selects every context. An empty
// batch denotes end of input. Implementations must not return more than limit
// events, repeat a position, or return positions out of order.
type BatchEventReader interface {
	ReadBatch(ctx context.Context, after *EventBatchCursor, boundedContext string, limit int) ([]DomainEventEntry, error)
}

// RebuildProjector is the projection boundary used by clean rebuilds.
// Incremental projection delivery must call this same Apply method so duplicate
// and stale event handling is identical in incremental and rebuild paths.
type RebuildProjector interface {
	// Reset removes all projection state, including secondary views and cursors.
	Reset(ctx context.Context) error
	// Apply applies one event and ignores duplicates/stale versions as appropriate.
	Apply(ctx context.Context, entry DomainEventEntry) error
}

// RebuildConfig configures a clean projection rebuild.
type RebuildConfig struct {
	// BatchSize is the maximum number of events read and applied per batch.
	// Zero selects DefaultRebuildBatchSize; values above MaxRebuildBatchSize fail.
	BatchSize int
	// BoundedContext restricts replay to one context. Empty selects all contexts.
	BoundedContext string
}

// RebuildService rebuilds projections through bounded, keyset-paginated reads.
// It is safe to retry RebuildAsync after an error: every attempt starts with Reset
// and a nil cursor. Projection atomicity and coordination with live writes remain
// responsibilities of the RebuildProjector and its caller.
type RebuildService struct {
	reader    BatchEventReader
	projector RebuildProjector
	config    RebuildConfig
}

// NewRebuildService validates dependencies and constructs a rebuild service.
func NewRebuildService(reader BatchEventReader, projector RebuildProjector, config RebuildConfig) (*RebuildService, error) {
	if reader == nil {
		return nil, errors.New("rebuild batch reader is nil")
	}
	if projector == nil {
		return nil, errors.New("rebuild projector is nil")
	}
	if config.BatchSize == 0 {
		config.BatchSize = DefaultRebuildBatchSize
	}
	if config.BatchSize < 0 {
		return nil, fmt.Errorf("rebuild batch size %d must be positive", config.BatchSize)
	}
	if config.BatchSize > MaxRebuildBatchSize {
		return nil, fmt.Errorf("rebuild batch size %d exceeds maximum %d", config.BatchSize, MaxRebuildBatchSize)
	}
	return &RebuildService{reader: reader, projector: projector, config: config}, nil
}

// RebuildAsync resets projection state and replays every selected event.
// The read cursor advances only after the complete batch has been validated and
// every event in it has applied successfully. Any reset, read, apply, validation,
// or cancellation error stops the rebuild and is returned with operation context;
// a partially rebuilt projection is never reported as success.
func (s *RebuildService) RebuildAsync(ctx context.Context) error {
	if ctx == nil {
		return errors.New("rebuild projections: context is nil")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("rebuild projections: %w", err)
	}
	if err := s.projector.Reset(ctx); err != nil {
		return fmt.Errorf("reset projections for rebuild: %w", err)
	}

	var cursor *EventBatchCursor
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("rebuild projections before batch after %s: %w", formatRebuildCursor(cursor), err)
		}
		batch, err := s.reader.ReadBatch(ctx, cursor, s.config.BoundedContext, s.config.BatchSize)
		if err != nil {
			return fmt.Errorf("read rebuild batch after %s: %w", formatRebuildCursor(cursor), err)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("rebuild projections after read at %s: %w", formatRebuildCursor(cursor), err)
		}
		if len(batch) == 0 {
			return nil
		}
		if len(batch) > s.config.BatchSize {
			return fmt.Errorf("validate rebuild batch after %s: reader returned %d events with limit %d", formatRebuildCursor(cursor), len(batch), s.config.BatchSize)
		}

		// Validate the complete page before applying any of it. Besides catching a
		// broken reader, strict progress prevents a repeated cursor from looping.
		batchCursor := EventBatchCursor{}
		if cursor != nil {
			batchCursor = *cursor
		}
		for i, entry := range batch {
			if s.config.BoundedContext != "" && entry.BoundedContext != s.config.BoundedContext {
				return fmt.Errorf("validate rebuild batch after %s: event %d has bounded context %q, want %q", formatRebuildCursor(cursor), i, entry.BoundedContext, s.config.BoundedContext)
			}
			if (cursor != nil || i > 0) && compareEntryToRebuildCursor(entry, batchCursor) <= 0 {
				return fmt.Errorf("validate rebuild batch after %s: event %d at %s/%d does not advance the (ID, Version) cursor", formatRebuildCursor(cursor), i, entry.ID, entry.Version)
			}
			batchCursor = EventBatchCursor{ID: entry.ID, Version: entry.Version}
		}

		for i, entry := range batch {
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("rebuild projections before apply at %s/%d: %w", entry.ID, entry.Version, err)
			}
			if err := s.projector.Apply(ctx, entry); err != nil {
				return fmt.Errorf("apply rebuild event %d at %s/%d: %w", i, entry.ID, entry.Version, err)
			}
		}
		appliedCursor := batchCursor
		cursor = &appliedCursor
	}
}

func compareEntryToRebuildCursor(entry DomainEventEntry, cursor EventBatchCursor) int {
	if comparison := bytes.Compare(entry.ID[:], cursor.ID[:]); comparison != 0 {
		return comparison
	}
	switch {
	case entry.Version < cursor.Version:
		return -1
	case entry.Version > cursor.Version:
		return 1
	default:
		return 0
	}
}

func formatRebuildCursor(cursor *EventBatchCursor) string {
	if cursor == nil {
		return "start"
	}
	return fmt.Sprintf("%s/%d", cursor.ID, cursor.Version)
}

// PostgresBatchEventReader reads bounded event pages from the same physical
// schema and row mapping as FullEventSourcingRepository.
type PostgresBatchEventReader struct {
	pool  *pgxpool.Pool
	names eventStoreNames
}

// NewPostgresBatchEventReader uses FullEventSourcingRepository's existing pool
// and validated naming options without changing the repository or its database.
func NewPostgresBatchEventReader(repository *FullEventSourcingRepository) (*PostgresBatchEventReader, error) {
	if repository == nil {
		return nil, errors.New("postgres batch reader repository is nil")
	}
	names, err := repository.opts.eventStoreNames()
	if err != nil {
		return nil, fmt.Errorf("postgres batch reader options: %w", err)
	}
	if repository.pool == nil {
		return nil, errors.New("postgres batch reader pool is nil")
	}
	return &PostgresBatchEventReader{pool: repository.pool, names: names}, nil
}

// ReadBatch executes a keyset query ordered by (ID, Version) and always applies
// a SQL LIMIT. It does not issue an unbounded SELECT or mutate the event store.
func (r *PostgresBatchEventReader) ReadBatch(ctx context.Context, after *EventBatchCursor, boundedContext string, limit int) ([]DomainEventEntry, error) {
	if ctx == nil {
		return nil, errors.New("read postgres event batch: context is nil")
	}
	if limit <= 0 || limit > MaxRebuildBatchSize {
		return nil, fmt.Errorf("read postgres event batch: limit %d must be between 1 and %d", limit, MaxRebuildBatchSize)
	}
	if r == nil || r.pool == nil {
		return nil, errors.New("read postgres event batch: reader is not initialized")
	}

	predicates := make([]string, 0, 2)
	arguments := make([]any, 0, 4)
	if after != nil {
		arguments = append(arguments, after.ID, after.Version)
		predicates = append(predicates, fmt.Sprintf(`(%[1]s > $1 OR (%[1]s = $1 AND %[2]s > $2))`, r.names.id, r.names.version))
	}
	if boundedContext != "" {
		arguments = append(arguments, boundedContext)
		predicates = append(predicates, fmt.Sprintf(`%s = $%d`, r.names.boundedContext, len(arguments)))
	}
	arguments = append(arguments, limit)

	query := fmt.Sprintf(`SELECT %s FROM %s`, r.names.domainEventColumns, r.names.domainEvents)
	if len(predicates) > 0 {
		query += ` WHERE ` + strings.Join(predicates, ` AND `)
	}
	query += fmt.Sprintf(` ORDER BY %s, %s LIMIT $%d`, r.names.id, r.names.version, len(arguments))

	rows, err := r.pool.Query(ctx, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("read postgres event batch after %s: %w", formatRebuildCursor(after), err)
	}
	defer rows.Close()
	entries, err := scanDomainEventRows(rows)
	if err != nil {
		return nil, fmt.Errorf("scan postgres event batch after %s: %w", formatRebuildCursor(after), err)
	}
	return entries, nil
}
