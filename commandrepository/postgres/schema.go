package postgres

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// InitializeSchema создаёт таблицы Event Store в PostgreSQL.
// GoLegacy preserves the original DDL. DotNetV1 matches the existing quoted
// .NET/Chat v1 tables, column types/nullability, primary keys and indexes.
func InitializeSchema(ctx context.Context, pool *pgxpool.Pool, opts Options, logger *slog.Logger) error {
	names, err := opts.eventStoreNames()
	if err != nil {
		return fmt.Errorf("initialize event store schema: %w", err)
	}

	var query string
	switch opts.NamingMode {
	case GoLegacy:
		query = fmt.Sprintf(`
CREATE SCHEMA IF NOT EXISTS %s;

CREATE TABLE IF NOT EXISTS %s (
    %s UUID NOT NULL,
    %s BIGINT NOT NULL,
    %s UUID NOT NULL,
    %s TEXT NOT NULL,
    %s TEXT NOT NULL,
    %s TEXT NOT NULL,
    %s JSONB NOT NULL DEFAULT '{}',
    %s TEXT NOT NULL,
    %s TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (%s, %s)
);

CREATE INDEX IF NOT EXISTS %s ON %s (%s);

CREATE TABLE IF NOT EXISTS %s (
    %s UUID NOT NULL,
    %s BIGINT NOT NULL,
    %s JSONB NOT NULL,
    %s TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (%s, %s)
);

CREATE TABLE IF NOT EXISTS %s (
    %s UUID PRIMARY KEY,
    %s BIGINT NOT NULL,
    %s JSONB NOT NULL,
    %s TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
`,
			names.schema,
			names.domainEvents,
			names.id, names.version, names.correlationToken, names.boundedContext,
			names.commandName, names.subjectName, names.changedValueObjects,
			names.result, names.createdAt, names.id, names.version,
			names.correlationIndexName, names.domainEvents, names.correlationToken,
			names.snapshots,
			names.id, names.version, names.aggregateJSON, names.createdAt, names.id, names.version,
			names.aggregateStates,
			names.id, names.version, names.aggregateJSON, names.updatedAt,
		)
	case DotNetV1:
		query = fmt.Sprintf(`
CREATE SCHEMA IF NOT EXISTS %s;

CREATE TABLE IF NOT EXISTS %s (
    %s uuid NOT NULL,
    %s bigint NOT NULL,
    %s uuid NOT NULL,
    %s character varying(256) NOT NULL,
    %s character varying(256) NOT NULL,
    %s character varying(256) NOT NULL,
    %s jsonb NULL,
    %s character varying(1024) NULL,
    %s timestamp with time zone NOT NULL,
    CONSTRAINT %s PRIMARY KEY (%s, %s)
);

CREATE TABLE IF NOT EXISTS %s (
    %s uuid NOT NULL,
    %s bigint NOT NULL,
    %s jsonb NOT NULL,
    %s timestamp with time zone NOT NULL,
    CONSTRAINT %s PRIMARY KEY (%s, %s)
);

CREATE TABLE IF NOT EXISTS %s (
    %s uuid NOT NULL,
    %s bigint NOT NULL,
    %s jsonb NOT NULL,
    %s timestamp with time zone NOT NULL,
    CONSTRAINT %s PRIMARY KEY (%s)
);

CREATE INDEX IF NOT EXISTS %s ON %s (%s);
CREATE INDEX IF NOT EXISTS %s ON %s (%s);
CREATE INDEX IF NOT EXISTS %s ON %s (%s);
`,
			names.schema,
			names.domainEvents,
			names.id, names.version, names.correlationToken, names.boundedContext,
			names.commandName, names.subjectName, names.changedValueObjects, names.result, names.createdAt,
			quoteStaticPostgreSQLIdentifier("PK_DomainEvents"), names.id, names.version,
			names.snapshots,
			names.id, names.version, names.aggregateJSON, names.createdAt,
			quoteStaticPostgreSQLIdentifier("PK_Snapshots"), names.id, names.version,
			names.aggregateStates,
			names.id, names.version, names.aggregateJSON, names.updatedAt,
			quoteStaticPostgreSQLIdentifier("PK_AggregateStates"), names.id,
			names.correlationIndexName, names.domainEvents, names.correlationToken,
			names.createdAtIndexName, names.domainEvents, names.createdAt,
			names.snapshotIDIndexName, names.snapshots, names.id,
		)
	default:
		// eventStoreNames rejects unknown modes; keep this guard close to DDL.
		return fmt.Errorf("initialize event store schema: unknown naming mode %d", opts.NamingMode)
	}

	if _, err := pool.Exec(ctx, query); err != nil {
		return fmt.Errorf("initialize event store schema: %w", err)
	}

	logger.Info("event store schema initialized", "schema", opts.SchemaName, "namingMode", opts.NamingMode)
	return nil
}
