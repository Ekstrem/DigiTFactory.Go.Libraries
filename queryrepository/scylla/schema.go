package scylla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

// InitializeSchema preserves the original no-context initializer. New code
// should use InitializeSchemaContext.
func InitializeSchema(session *gocql.Session, opts Options, logger *slog.Logger) error {
	return InitializeSchemaContext(context.Background(), session, opts, logger)
}

// InitializeSchemaContext creates the keyspace/table when AutoCreateSchema is
// true, then verifies the physical key. CREATE TABLE IF NOT EXISTS is never
// treated as proof of compatibility: the original id uuid PRIMARY KEY table
// returns ErrLegacySchema and must be migrated explicitly to another table.
func InitializeSchemaContext(ctx context.Context, session *gocql.Session, opts Options, logger *slog.Logger) error {
	return initializeSchemaContext(ctx, wrapSession(session), opts, logger)
}

func initializeSchemaContext(ctx context.Context, session cqlSession, opts Options, logger *slog.Logger) error {
	if !opts.AutoCreateSchema {
		return nil
	}
	if err := checkContext(ctx); err != nil {
		return fmt.Errorf("initialize scylla schema: %w", err)
	}
	if session == nil {
		return fmt.Errorf("initialize scylla schema: %w: nil session", ErrInvalidOptions)
	}
	opts, err := normalizeSchemaOptions(opts)
	if err != nil {
		return fmt.Errorf("initialize scylla schema: %w", err)
	}
	keyspace, err := quoteIdentifier(opts.Keyspace)
	if err != nil {
		return fmt.Errorf("initialize scylla schema: %w", err)
	}
	table, err := qualifiedTableName(opts)
	if err != nil {
		return fmt.Errorf("initialize scylla schema: %w", err)
	}

	createKeyspace := fmt.Sprintf(`
		CREATE KEYSPACE IF NOT EXISTS %s
		WITH replication = {
			'class': '%s',
			'replication_factor': %d
		}`, keyspace, opts.ReplicationStrategy, opts.ReplicationFactor)
	if err := session.Query(createKeyspace).WithContext(ctx).Exec(); err != nil {
		return fmt.Errorf("create keyspace: %w", err)
	}

	createTable := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			model_type text,
			id uuid,
			data text,
			version bigint,
			updated_at timestamp,
			PRIMARY KEY (model_type, id)
		)`, table)
	if err := session.Query(createTable).WithContext(ctx).Exec(); err != nil {
		return fmt.Errorf("create table: %w", err)
	}
	if err := validateSchema(ctx, session, opts); err != nil {
		return err
	}
	if logger != nil {
		logger.Info("ScyllaDB schema initialized", "keyspace", opts.Keyspace, "table", opts.TableName)
	}
	return nil
}

// ValidateSchema verifies PRIMARY KEY (model_type, id) without changing the
// database. Use it when AutoCreateSchema is false. No repository method performs
// a legacy/current dual-read.
func ValidateSchema(ctx context.Context, session *gocql.Session, opts Options) error {
	return validateSchema(ctx, wrapSession(session), opts)
}

func validateSchema(ctx context.Context, session cqlSession, opts Options) error {
	if err := checkContext(ctx); err != nil {
		return fmt.Errorf("validate scylla schema: %w", err)
	}
	if session == nil {
		return fmt.Errorf("validate scylla schema: %w: nil session", ErrInvalidOptions)
	}
	opts, err := normalizeOptions(opts)
	if err != nil {
		return fmt.Errorf("validate scylla schema: %w", err)
	}
	columns, err := readSchemaColumns(ctx, session, opts.Keyspace, opts.TableName)
	if err != nil {
		return err
	}
	return validateCurrentPhysicalKey(opts.Keyspace, opts.TableName, columns)
}

type columnMetadata struct {
	name     string
	kind     string
	position *int
}

func readSchemaColumns(ctx context.Context, session cqlSession, keyspace, table string) ([]columnMetadata, error) {
	const statement = `SELECT column_name, kind, position FROM system_schema.columns WHERE keyspace_name = ? AND table_name = ?`
	iter := session.Query(statement, keyspace, table).WithContext(ctx).Iter()
	var columns []columnMetadata
	for {
		var column columnMetadata
		if !iter.Scan(&column.name, &column.kind, &column.position) {
			break
		}
		columns = append(columns, column)
	}
	if err := iter.Close(); err != nil {
		return nil, fmt.Errorf("read scylla schema metadata: %w", err)
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("%w: table %s.%s has no metadata or does not exist", ErrSchemaMismatch, keyspace, table)
	}
	return columns, nil
}

func validateCurrentPhysicalKey(keyspace, table string, columns []columnMetadata) error {
	partition := make([]columnMetadata, 0, 2)
	clustering := make([]columnMetadata, 0, 2)
	for _, column := range columns {
		switch column.kind {
		case "partition_key":
			partition = append(partition, column)
		case "clustering":
			clustering = append(clustering, column)
		}
	}
	legacyID := false
	for _, column := range partition {
		if column.name == "id" {
			legacyID = true
		}
	}
	if legacyID && len(partition) == 1 && len(clustering) == 0 {
		return fmt.Errorf("%w: %s.%s uses id as a partition key; choose a new Options.TableName and call MigrateLegacySchema", ErrLegacySchema, keyspace, table)
	}
	if len(partition) != 1 || partition[0].name != "model_type" || !positionIsZero(partition[0].position) ||
		len(clustering) != 1 || clustering[0].name != "id" || !positionIsZero(clustering[0].position) {
		return fmt.Errorf("%w: %s.%s must have PRIMARY KEY (model_type, id)", ErrSchemaMismatch, keyspace, table)
	}
	return nil
}

func validateLegacyPhysicalKey(keyspace, table string, columns []columnMetadata) error {
	var partition, clustering []columnMetadata
	hasModelType, hasData, hasUpdatedAt := false, false, false
	for _, column := range columns {
		switch column.kind {
		case "partition_key":
			partition = append(partition, column)
		case "clustering":
			clustering = append(clustering, column)
		}
		switch column.name {
		case "model_type":
			hasModelType = true
		case "data":
			hasData = true
		case "updated_at":
			hasUpdatedAt = true
		}
	}
	if len(partition) != 1 || partition[0].name != "id" || !positionIsZero(partition[0].position) || len(clustering) != 0 || !hasModelType || !hasData || !hasUpdatedAt {
		return fmt.Errorf("%w: %s.%s is not the supported legacy id uuid PRIMARY KEY table", ErrSchemaMismatch, keyspace, table)
	}
	return nil
}

func positionIsZero(position *int) bool { return position != nil && *position == 0 }

// MigrateLegacySchema explicitly copies the original id-only table into an
// already initialized composite-key target. legacyTableName must be in the same
// keyspace and differ from Options.TableName. The source is scanned as the exact
// legacy layout (id, model_type, data, updated_at); no dual-read is performed.
//
// Each target row uses INSERT ... IF NOT EXISTS. Existing rows with identical
// JSON are skipped without changing their version, making retries resumable;
// different rows return ErrMigrationConflict and are never overwritten. The
// source is not dropped or modified. The overall
// copy is not transactional: an error can leave copied target rows, and rerunning
// is safe for those identical rows. Callers must still switch reads explicitly
// after validating the migrated data and must not use the legacy table for two
// model types sharing a UUID (the old key could never represent both).
func MigrateLegacySchema(ctx context.Context, session *gocql.Session, opts Options, legacyTableName string, logger *slog.Logger) error {
	return migrateLegacySchema(ctx, wrapSession(session), opts, legacyTableName, logger)
}

func migrateLegacySchema(ctx context.Context, session cqlSession, opts Options, legacyTableName string, logger *slog.Logger) error {
	if legacyTableName == opts.TableName {
		return fmt.Errorf("migrate scylla schema: %w: source and target table are identical", ErrInvalidOptions)
	}
	if err := checkContext(ctx); err != nil {
		return fmt.Errorf("migrate scylla schema: %w", err)
	}
	if session == nil {
		return fmt.Errorf("migrate scylla schema: %w: nil session", ErrInvalidOptions)
	}
	opts, err := normalizeOptions(opts)
	if err != nil {
		return fmt.Errorf("migrate scylla schema: %w", err)
	}
	legacyTable, err := qualifiedTableName(Options{Keyspace: opts.Keyspace, TableName: legacyTableName})
	if err != nil {
		return fmt.Errorf("migrate scylla schema: %w", err)
	}
	targetTable, err := qualifiedTableName(opts)
	if err != nil {
		return fmt.Errorf("migrate scylla schema: %w", err)
	}

	legacyColumns, err := readSchemaColumns(ctx, session, opts.Keyspace, legacyTableName)
	if err != nil {
		return err
	}
	if err := validateLegacyPhysicalKey(opts.Keyspace, legacyTableName, legacyColumns); err != nil {
		return err
	}
	targetColumns, err := readSchemaColumns(ctx, session, opts.Keyspace, opts.TableName)
	if err != nil {
		return err
	}
	if err := validateCurrentPhysicalKey(opts.Keyspace, opts.TableName, targetColumns); err != nil {
		return err
	}

	selectStatement := fmt.Sprintf(`SELECT id, model_type, data, updated_at FROM %s`, legacyTable)
	iter := session.Query(selectStatement).WithContext(ctx).PageSize(opts.PageSize).Iter()
	insertStatement := fmt.Sprintf(`INSERT INTO %s (model_type, id, data, version, updated_at)
		VALUES (?, ?, ?, NULL, ?) IF NOT EXISTS`, targetTable)
	for {
		var id uuid.UUID
		var modelType string
		var data *string
		var updatedAt *time.Time
		if !iter.Scan(&id, &modelType, &data, &updatedAt) {
			break
		}
		if modelType == "" {
			return closeMigrationWithError(iter, fmt.Errorf("migrate scylla schema: %w: empty model type for id %s", ErrInvalidOptions, id))
		}
		if data == nil {
			return closeMigrationWithError(iter, fmt.Errorf("migrate scylla schema: %w at id %s", ErrNullData, id))
		}
		if !json.Valid([]byte(*data)) {
			return closeMigrationWithError(iter, fmt.Errorf("migrate scylla schema: invalid legacy JSON at id %s", id))
		}
		var updatedAtValue any
		if updatedAt != nil {
			updatedAtValue = *updatedAt
		}
		existing := make(map[string]any)
		applied, err := session.Query(insertStatement, modelType, cqlUUID(id), *data, updatedAtValue).
			WithContext(ctx).
			SerialConsistency(opts.SerialConsistency).
			MapScanCAS(existing)
		if err != nil {
			return closeMigrationWithError(iter, fmt.Errorf("migrate scylla row %s/%s: %w", modelType, id, err))
		}
		if applied {
			continue
		}
		existingData, hasStringData := existing["data"].(string)
		if hasStringData && existingData == *data {
			continue
		}
		return closeMigrationWithError(iter, fmt.Errorf("%w: model type %q id %s", ErrMigrationConflict, modelType, id))
	}
	if err := iter.Close(); err != nil {
		return fmt.Errorf("migrate scylla schema iteration (some rows may already be copied): %w", err)
	}
	if logger != nil {
		logger.Info("ScyllaDB legacy schema migrated", "keyspace", opts.Keyspace, "source", legacyTableName, "target", opts.TableName)
	}
	return nil
}

func closeMigrationWithError(iter cqlIter, migrationErr error) error {
	if closeErr := iter.Close(); closeErr != nil {
		migrationErr = errors.Join(migrationErr, closeErr)
	}
	return migrationErr
}
