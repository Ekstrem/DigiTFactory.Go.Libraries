package scylla

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

type schemaColumn struct {
	name     string
	kind     string
	position *int
}

func schemaMetadataQuery(columns ...schemaColumn) *fakeQuery {
	iter := &fakeIter{}
	for _, column := range columns {
		column := column
		iter.rows = append(iter.rows, func(dest ...any) error {
			*(dest[0].(*string)) = column.name
			*(dest[1].(*string)) = column.kind
			*(dest[2].(**int)) = column.position
			return nil
		})
	}
	return &fakeQuery{iter: iter}
}

func zeroPosition() *int {
	value := 0
	return &value
}

func currentSchemaColumns() []schemaColumn {
	return []schemaColumn{
		{name: "model_type", kind: "partition_key", position: zeroPosition()},
		{name: "id", kind: "clustering", position: zeroPosition()},
		{name: "data", kind: "regular"},
		{name: "version", kind: "regular"},
		{name: "updated_at", kind: "regular"},
	}
}

func legacySchemaColumns() []schemaColumn {
	return []schemaColumn{
		{name: "id", kind: "partition_key", position: zeroPosition()},
		{name: "data", kind: "regular"},
		{name: "model_type", kind: "regular"},
		{name: "updated_at", kind: "regular"},
	}
}

func TestInitializeSchemaCreatesCompositeKeyAndValidatesExistingTable(t *testing.T) {
	createKeyspace := &fakeQuery{}
	createTable := &fakeQuery{}
	metadata := schemaMetadataQuery(currentSchemaColumns()...)
	session := newFakeSession(t, createKeyspace, createTable, metadata)
	if err := initializeSchemaContext(context.Background(), session, DefaultOptions(), nil); err != nil {
		t.Fatalf("initializeSchemaContext: %v", err)
	}
	session.assertDrained()
	assertCQL(t, createKeyspace.statement, `CREATE KEYSPACE IF NOT EXISTS "read_models" WITH replication = { 'class': 'SimpleStrategy', 'replication_factor': 1 }`)
	assertCQL(t, createTable.statement, `CREATE TABLE IF NOT EXISTS "read_models"."projections" ( model_type text, id uuid, data text, version bigint, updated_at timestamp, PRIMARY KEY (model_type, id) )`)
	assertCQL(t, metadata.statement, `SELECT column_name, kind, position FROM system_schema.columns WHERE keyspace_name = ? AND table_name = ?`)
	if metadata.values[0] != "read_models" || metadata.values[1] != "projections" {
		t.Errorf("metadata values = %#v", metadata.values)
	}
}

func TestInitializeSchemaRejectsLegacyIDOnlyPrimaryKey(t *testing.T) {
	session := newFakeSession(t, &fakeQuery{}, &fakeQuery{}, schemaMetadataQuery(legacySchemaColumns()...))
	err := initializeSchemaContext(context.Background(), session, DefaultOptions(), nil)
	if !errors.Is(err, ErrLegacySchema) {
		t.Fatalf("error = %v, want ErrLegacySchema", err)
	}
}

func TestValidateSchemaRejectsMismatchAndMetadataFailure(t *testing.T) {
	mismatch := schemaMetadataQuery(
		schemaColumn{name: "id", kind: "partition_key", position: zeroPosition()},
		schemaColumn{name: "model_type", kind: "clustering", position: zeroPosition()},
	)
	session := newFakeSession(t, mismatch)
	if err := validateSchema(context.Background(), session, DefaultOptions()); !errors.Is(err, ErrSchemaMismatch) {
		t.Fatalf("reversed key error = %v", err)
	}

	iterationErr := errors.New("metadata unavailable")
	broken := schemaMetadataQuery(currentSchemaColumns()...)
	broken.iter.(*fakeIter).closeErr = iterationErr
	session = newFakeSession(t, broken)
	if err := validateSchema(context.Background(), session, DefaultOptions()); !errors.Is(err, iterationErr) {
		t.Fatalf("metadata iteration error = %v", err)
	}
}

func TestInitializeSchemaNoOpAndCancellationDoNotAccessDatabase(t *testing.T) {
	opts := DefaultOptions()
	opts.AutoCreateSchema = false
	session := newFakeSession(t)
	if err := initializeSchemaContext(context.Background(), session, opts, nil); err != nil {
		t.Fatalf("disabled initializer: %v", err)
	}
	opts.AutoCreateSchema = true
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := initializeSchemaContext(ctx, session, opts, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled initializer error = %v", err)
	}
	if len(session.queries) != 0 {
		t.Fatal("no-op or canceled initializer accessed the database")
	}
}

func TestMigrateLegacySchemaCopiesOnlyExplicitLegacyRows(t *testing.T) {
	sourceMetadata := schemaMetadataQuery(legacySchemaColumns()...)
	targetMetadata := schemaMetadataQuery(currentSchemaColumns()...)
	id := uuid.New()
	data := `{"id":"` + id.String() + `","text":"Привет 🌍","nullable":null}`
	updatedAt := time.Unix(123, 0).UTC()
	sourceRows := &fakeIter{rows: []func(...any) error{func(dest ...any) error {
		*(dest[0].(*gocql.UUID)) = gocql.UUID(id)
		*(dest[1].(*string)) = "messages"
		*(dest[2].(**string)) = &data
		*(dest[3].(**time.Time)) = &updatedAt
		return nil
	}}}
	selectRows := &fakeQuery{iter: sourceRows}
	insert := &fakeQuery{mapScanCAS: func(map[string]any) (bool, error) { return true, nil }}
	session := newFakeSession(t, sourceMetadata, targetMetadata, selectRows, insert)
	if err := migrateLegacySchema(context.Background(), session, DefaultOptions(), "legacy_projections", nil); err != nil {
		t.Fatalf("migrateLegacySchema: %v", err)
	}
	session.assertDrained()
	assertCQL(t, selectRows.statement, `SELECT id, model_type, data, updated_at FROM "read_models"."legacy_projections"`)
	assertCQL(t, insert.statement, `INSERT INTO "read_models"."projections" (model_type, id, data, version, updated_at) VALUES (?, ?, ?, NULL, ?) IF NOT EXISTS`)
	if len(insert.values) != 4 || insert.values[0] != "messages" || insert.values[1] != cqlUUID(id) || insert.values[2] != data || insert.values[3] != updatedAt {
		t.Errorf("migration insert values = %#v", insert.values)
	}
	if insert.serialConsistency == 0 {
		t.Error("migration LWT did not set serial consistency")
	}
}

func TestMigrateLegacySchemaRejectsConflictWithoutOverwriting(t *testing.T) {
	id := uuid.New()
	data := `{"value":1}`
	sourceRows := &fakeIter{rows: []func(...any) error{func(dest ...any) error {
		*(dest[0].(*gocql.UUID)) = gocql.UUID(id)
		*(dest[1].(*string)) = "messages"
		*(dest[2].(**string)) = &data
		*(dest[3].(**time.Time)) = nil
		return nil
	}}}
	insert := &fakeQuery{mapScanCAS: func(existing map[string]any) (bool, error) {
		existing["data"] = `{"value":2}`
		return false, nil
	}}
	session := newFakeSession(t,
		schemaMetadataQuery(legacySchemaColumns()...),
		schemaMetadataQuery(currentSchemaColumns()...),
		&fakeQuery{iter: sourceRows},
		insert,
	)
	if err := migrateLegacySchema(context.Background(), session, DefaultOptions(), "legacy_projections", nil); !errors.Is(err, ErrMigrationConflict) {
		t.Fatalf("migration conflict error = %v", err)
	}
}

func TestMigrateLegacySchemaSkipsIdenticalTargetWithoutDependingOnNULLMapEncoding(t *testing.T) {
	id := uuid.New()
	data := `{"value":1}`
	sourceRows := &fakeIter{rows: []func(...any) error{func(dest ...any) error {
		*(dest[0].(*gocql.UUID)) = gocql.UUID(id)
		*(dest[1].(*string)) = "messages"
		*(dest[2].(**string)) = &data
		*(dest[3].(**time.Time)) = nil
		return nil
	}}}
	insert := &fakeQuery{mapScanCAS: func(existing map[string]any) (bool, error) {
		existing["data"] = data
		// gocql MapScanCAS materializes bigint destinations as int64, including
		// a CQL NULL, so idempotency must not depend on a nil map value.
		existing["version"] = int64(0)
		return false, nil
	}}
	session := newFakeSession(t,
		schemaMetadataQuery(legacySchemaColumns()...),
		schemaMetadataQuery(currentSchemaColumns()...),
		&fakeQuery{iter: sourceRows},
		insert,
	)
	if err := migrateLegacySchema(context.Background(), session, DefaultOptions(), "legacy_projections", nil); err != nil {
		t.Fatalf("identical migration retry = %v, want success", err)
	}
	session.assertDrained()
}

func TestMigrateLegacySchemaRejectsSameSourceAndTarget(t *testing.T) {
	session := newFakeSession(t)
	if err := migrateLegacySchema(context.Background(), session, DefaultOptions(), "projections", nil); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("same-table migration error = %v", err)
	}
	if len(session.queries) != 0 {
		t.Fatal("invalid migration accessed the database")
	}
}
