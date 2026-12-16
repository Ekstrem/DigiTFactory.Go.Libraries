package postgres

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type domainEventRow interface {
	Scan(dest ...any) error
}

type domainEventRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

type commandExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func scanDomainEvent(row domainEventRow) (DomainEventEntry, error) {
	var entry DomainEventEntry
	var changedValueObjects sql.NullString
	var result sql.NullString
	if err := row.Scan(
		&entry.ID,
		&entry.Version,
		&entry.CorrelationToken,
		&entry.BoundedContext,
		&entry.CommandName,
		&entry.SubjectName,
		&changedValueObjects,
		&result,
		&entry.CreatedAt,
	); err != nil {
		return DomainEventEntry{}, err
	}
	// DomainEventEntry historically exposes strings. Preserve that API while
	// mapping SQL NULL in legacy/.NET records to the empty compatibility value.
	if changedValueObjects.Valid {
		entry.ChangedValueObjectsJSON = changedValueObjects.String
	}
	if result.Valid {
		entry.Result = result.String
	}
	entry.CreatedAt = entry.CreatedAt.UTC()
	return entry, nil
}

func scanDomainEventRows(rows domainEventRows) ([]DomainEventEntry, error) {
	var entries []DomainEventEntry
	for rows.Next() {
		entry, err := scanDomainEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	return entries, nil
}

func prepareEventForSave(entry *DomainEventEntry) error {
	if entry == nil {
		return errors.New("domain event entry is nil")
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	} else {
		entry.CreatedAt = entry.CreatedAt.UTC()
	}
	return nil
}

func insertDomainEvent(ctx context.Context, executor commandExecutor, names eventStoreNames, entry *DomainEventEntry) error {
	query := fmt.Sprintf(`INSERT INTO %s (%s)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)`, names.domainEvents, names.domainEventColumns)
	_, err := executor.Exec(ctx, query,
		entry.ID,
		entry.Version,
		entry.CorrelationToken,
		entry.BoundedContext,
		entry.CommandName,
		entry.SubjectName,
		entry.ChangedValueObjectsJSON,
		entry.Result,
		entry.CreatedAt,
	)
	return err
}

// saveEventExpected serializes appends for one aggregate with a
// transaction-scoped PostgreSQL advisory lock, then checks MAX(version) and
// inserts in that same transaction. COUNT is intentionally not involved.
func saveEventExpected(ctx context.Context, pool *pgxpool.Pool, opts Options, entry *DomainEventEntry, expectedVersion int64) error {
	if entry == nil {
		return errors.New("domain event entry is nil")
	}
	names, err := opts.eventStoreNames()
	if err != nil {
		return fmt.Errorf("save event with expected version: %w", err)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin expected-version append: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// A UUID is mapped to one bigint lock key. Different UUIDs may share a lock;
	// that can only add serialization and cannot weaken the version check.
	lockKey := int64(binary.BigEndian.Uint64(entry.ID[:8]))
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockKey); err != nil {
		return fmt.Errorf("lock event stream: %w", err)
	}

	currentVersionQuery := fmt.Sprintf(`SELECT COALESCE(MAX(%s), 0) FROM %s WHERE %s = $1`,
		names.version, names.domainEvents, names.id)
	var actualVersion int64
	if err := tx.QueryRow(ctx, currentVersionQuery, entry.ID).Scan(&actualVersion); err != nil {
		return fmt.Errorf("read current event stream version: %w", err)
	}
	if actualVersion != expectedVersion {
		return &VersionConflictError{
			ID:              entry.ID,
			ExpectedVersion: expectedVersion,
			ActualVersion:   actualVersion,
		}
	}

	if err := prepareEventForSave(entry); err != nil {
		return err
	}
	if err := insertDomainEvent(ctx, tx, names, entry); err != nil {
		return fmt.Errorf("insert expected-version event: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit expected-version append: %w", err)
	}
	return nil
}
