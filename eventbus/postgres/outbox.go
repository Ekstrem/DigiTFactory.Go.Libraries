package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
)

const outboxSchemaVersion = 2

var safeOutboxIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type outboxNames struct {
	schema    string
	table     string
	qualified string
	index     string
}

func newOutboxNames(opts Options) (outboxNames, error) {
	schema, err := quoteOutboxIdentifier(opts.SchemaName)
	if err != nil {
		return outboxNames{}, fmt.Errorf("outbox schema: %w", err)
	}
	table, err := quoteOutboxIdentifier(opts.TableName)
	if err != nil {
		return outboxNames{}, fmt.Errorf("outbox table: %w", err)
	}
	index, err := quoteOutboxIdentifier("ix_" + opts.TableName + "_unprocessed")
	if err != nil {
		return outboxNames{}, fmt.Errorf("outbox index: %w", err)
	}
	return outboxNames{
		schema:    schema,
		table:     table,
		qualified: schema + "." + table,
		index:     index,
	}, nil
}

func quoteOutboxIdentifier(identifier string) (string, error) {
	// Dynamic SQL identifiers are restricted to one ASCII PostgreSQL identifier.
	// Values are passed separately as query arguments, never interpolated here.
	// The 63-byte limit is exact because this grammar accepts ASCII only.
	if len(identifier) == 0 || len(identifier) > 63 || !safeOutboxIdentifier.MatchString(identifier) {
		return "", fmt.Errorf("unsafe PostgreSQL identifier %q", identifier)
	}
	return `"` + identifier + `"`, nil
}

type outboxMigration struct {
	version    int
	statements []string
}

func outboxMigrations(names outboxNames) []outboxMigration {
	return []outboxMigration{
		{
			version: 2,
			statements: []string{
				// Nullable additions preserve every legacy row without a table rewrite.
				// Readers must scan nullable values and default context_name to
				// bounded_context, microservice_version to 0, and a NULL reason to "".
				fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS context_name TEXT NULL", names.qualified),
				fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS microservice_version INTEGER NULL", names.qualified),
			},
		},
	}
}

// InitializeOutbox creates the outbox table when AutoCreateTable is true and
// always applies additive migrations to an existing table. AutoCreateTable=false
// therefore does not bypass schema upgrades; if the table is absent, migration
// returns an error instead of silently succeeding.
//
// Version 2 adds nullable context_name and microservice_version columns. It does
// not backfill, rewrite, drop, rename, or tighten legacy data. Readers must use
// nullable scans/defaults for those columns until all readers have been upgraded.
func InitializeOutbox(ctx context.Context, pool *pgxpool.Pool, opts Options, logger *slog.Logger) error {
	names, err := newOutboxNames(opts)
	if err != nil {
		return fmt.Errorf("initialize outbox: %w", err)
	}
	if pool == nil {
		return errors.New("initialize outbox: pool is nil")
	}
	if logger == nil {
		logger = slog.Default()
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin outbox initialization: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if opts.AutoCreateTable {
		createSQL := fmt.Sprintf(`
CREATE SCHEMA IF NOT EXISTS %s;
CREATE TABLE IF NOT EXISTS %s (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bounded_context TEXT NOT NULL,
    context_name TEXT NULL,
    aggregate_id UUID NOT NULL,
    version BIGINT NOT NULL,
    correlation_token UUID NOT NULL,
    command_name TEXT NOT NULL,
    subject_name TEXT NOT NULL,
    command_version BIGINT NOT NULL,
    changed_value_objects JSONB NOT NULL DEFAULT '{}',
    microservice_version INTEGER NULL,
    result TEXT NOT NULL,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ NULL
);
CREATE INDEX IF NOT EXISTS %s
    ON %s (created_at) WHERE processed_at IS NULL;
`, names.schema, names.qualified, names.index, names.qualified)
		if _, err := tx.Exec(ctx, createSQL); err != nil {
			return fmt.Errorf("create outbox table: %w", err)
		}
	}

	for _, migration := range outboxMigrations(names) {
		for _, statement := range migration.statements {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return fmt.Errorf("migrate outbox table to version %d: %w", migration.version, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit outbox initialization: %w", err)
	}

	logger.Info("outbox table initialized",
		"schema", opts.SchemaName,
		"table", opts.TableName,
		"version", outboxSchemaVersion,
		"autoCreate", opts.AutoCreateTable)
	return nil
}
