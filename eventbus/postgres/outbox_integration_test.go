//go:build integration

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultOutboxIntegrationPostgresDSN = "postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable"

func TestOutboxUpgradeAndProducerIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool := newOutboxIntegrationPool(t)
	opts := DefaultOptions()
	opts.SchemaName = "outbox_integration"
	opts.TableName = "events"
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	qualified := qualifiedOutboxIntegrationName(opts)
	createLegacyOutboxIntegrationTable(t, ctx, pool, opts)
	legacyEnvelope := insertLegacyOutboxIntegrationRow(t, ctx, pool, opts)

	// AutoCreateTable controls creation only. It must not bypass the additive
	// upgrade of an already existing v1 table.
	opts.AutoCreateTable = false
	if err := InitializeOutbox(ctx, pool, opts, discardProducerLogger()); err != nil {
		t.Fatalf("InitializeOutbox() upgrade with AutoCreateTable=false error = %v", err)
	}
	if err := InitializeOutbox(ctx, pool, opts, discardProducerLogger()); err != nil {
		t.Fatalf("InitializeOutbox() repeated upgrade error = %v", err)
	}
	assertCurrentOutboxIntegrationColumns(t, ctx, pool, opts)
	assertLegacyOutboxIntegrationRow(t, ctx, pool, opts, legacyEnvelope)

	producer := NewProducer(pool, opts, discardProducerLogger())
	t.Run("typed publish persists complete envelope", func(t *testing.T) {
		event := newProducerTestEvent()
		event.AggregateID = uuid.New()
		event.Command.CorrToken = uuid.New()
		before := time.Now().UTC().Add(-time.Second)
		if err := producer.Publish(ctx, event); err != nil {
			t.Fatalf("Publish() error = %v", err)
		}
		after := time.Now().UTC().Add(time.Second)
		envelope := readCurrentOutboxIntegrationEnvelope(t, ctx, pool, qualified, event.AggregateID)

		if envelope.BoundedContext != event.BoundedContextName || envelope.ContextName != event.ContextName {
			t.Errorf("contexts = (%q, %q), want (%q, %q)", envelope.BoundedContext, envelope.ContextName, event.BoundedContextName, event.ContextName)
		}
		if envelope.Version != event.Ver || envelope.CommandVersion != event.Command.Ver {
			t.Errorf("versions = (%d, %d), want acted-on/resulting (%d, %d)", envelope.Version, envelope.CommandVersion, event.Ver, event.Command.Ver)
		}
		if envelope.MsVersion != event.MsVersion {
			t.Errorf("MsVersion = %d, want %d", envelope.MsVersion, event.MsVersion)
		}
		if envelope.CreatedAt.Before(before) || envelope.CreatedAt.After(after) {
			t.Errorf("CreatedAt = %v, want between %v and %v", envelope.CreatedAt, before, after)
		}
		if envelope.CreatedAt.UTC().Location() != time.UTC {
			t.Errorf("CreatedAt UTC conversion location = %v, want UTC", envelope.CreatedAt.UTC().Location())
		}
		if !json.Valid([]byte(envelope.ChangedValueObjectsJSON)) {
			t.Fatalf("stored changed_value_objects is not JSON: %q", envelope.ChangedValueObjectsJSON)
		}
		if !strings.Contains(envelope.ChangedValueObjectsJSON, "9223372036854775807") ||
			!strings.Contains(envelope.ChangedValueObjectsJSON, "Žluťoučký Привет 中文 😀") {
			t.Errorf("stored JSONB lost Unicode/int64 payload: %s", envelope.ChangedValueObjectsJSON)
		}

		decoded, err := NewDomainEventSerializer(opts).FromEnvelope(envelope)
		if err != nil {
			t.Fatalf("FromEnvelope() stored event error = %v", err)
		}
		if !reflect.DeepEqual(decoded, event) {
			t.Errorf("typed database round trip =\n%#v\nwant\n%#v", decoded, event)
		}
	})

	t.Run("invalid typed VO writes no row", func(t *testing.T) {
		event := newProducerTestEvent()
		event.AggregateID = uuid.New()
		event.ChangedValueObjects = map[string]any{
			"Profile": &unregisteredProducerTestVO{Text: "not registered"},
		}
		err := producer.Publish(ctx, event)
		if !errors.Is(err, serialization.ErrUnregisteredType) {
			t.Fatalf("Publish() error = %v, want ErrUnregisteredType", err)
		}
		if got := countOutboxIntegrationRows(t, ctx, pool, qualified, event.AggregateID); got != 0 {
			t.Fatalf("outbox rows after serialization error = %d, want 0", got)
		}
	})

	t.Run("PublishTx honors caller rollback and commit", func(t *testing.T) {
		stateTable := pgx.Identifier{opts.SchemaName, "state_rows"}.Sanitize()
		if _, err := pool.Exec(ctx, "CREATE TABLE "+stateTable+" (id UUID PRIMARY KEY)"); err != nil {
			t.Fatalf("create caller state table: %v", err)
		}

		rollbackEvent := newProducerTestEvent()
		rollbackEvent.AggregateID = uuid.New()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("Begin() rollback transaction error = %v", err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO "+stateTable+" (id) VALUES ($1)", rollbackEvent.AggregateID); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("insert rollback caller state: %v", err)
		}
		if err := producer.PublishTx(ctx, tx, rollbackEvent); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("PublishTx() rollback case error = %v", err)
		}
		if got := countOutboxIntegrationRowsTx(t, ctx, tx, qualified, rollbackEvent.AggregateID); got != 1 {
			_ = tx.Rollback(ctx)
			t.Fatalf("outbox rows inside caller transaction = %d, want 1", got)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatalf("Rollback() error = %v", err)
		}
		if got := countOutboxIntegrationRows(t, ctx, pool, qualified, rollbackEvent.AggregateID); got != 0 {
			t.Fatalf("outbox rows after rollback = %d, want 0", got)
		}
		if got := countStateIntegrationRows(t, ctx, pool, stateTable, rollbackEvent.AggregateID); got != 0 {
			t.Fatalf("state rows after rollback = %d, want 0", got)
		}

		commitEvent := newProducerTestEvent()
		commitEvent.AggregateID = uuid.New()
		tx, err = pool.Begin(ctx)
		if err != nil {
			t.Fatalf("Begin() commit transaction error = %v", err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO "+stateTable+" (id) VALUES ($1)", commitEvent.AggregateID); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("insert commit caller state: %v", err)
		}
		if err := producer.PublishTx(ctx, tx, commitEvent); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("PublishTx() commit case error = %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("Commit() error = %v", err)
		}
		if got := countOutboxIntegrationRows(t, ctx, pool, qualified, commitEvent.AggregateID); got != 1 {
			t.Fatalf("outbox rows after commit = %d, want 1", got)
		}
		if got := countStateIntegrationRows(t, ctx, pool, stateTable, commitEvent.AggregateID); got != 1 {
			t.Fatalf("state rows after commit = %d, want 1", got)
		}
	})

	t.Run("disabled auto create does not hide a missing table", func(t *testing.T) {
		missingOpts := opts
		missingOpts.TableName = "missing_events"
		missingOpts.AutoCreateTable = false
		if err := InitializeOutbox(ctx, pool, missingOpts, discardProducerLogger()); err == nil {
			t.Fatal("InitializeOutbox() with missing table and AutoCreateTable=false error = nil")
		}
	})

	t.Run("auto create installs current schema repeatedly", func(t *testing.T) {
		autoOpts := opts
		autoOpts.TableName = "auto_events"
		autoOpts.AutoCreateTable = true
		for attempt := 1; attempt <= 2; attempt++ {
			if err := InitializeOutbox(ctx, pool, autoOpts, discardProducerLogger()); err != nil {
				t.Fatalf("InitializeOutbox() auto-create attempt %d error = %v", attempt, err)
			}
		}
		assertCurrentOutboxIntegrationColumns(t, ctx, pool, autoOpts)
	})
}

func createLegacyOutboxIntegrationTable(t *testing.T, ctx context.Context, pool *pgxpool.Pool, opts Options) {
	t.Helper()
	schema := pgx.Identifier{opts.SchemaName}.Sanitize()
	table := qualifiedOutboxIntegrationName(opts)
	statements := []string{
		"CREATE SCHEMA " + schema,
		fmt.Sprintf(`CREATE TABLE %s (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bounded_context TEXT NOT NULL,
    aggregate_id UUID NOT NULL,
    version BIGINT NOT NULL,
    correlation_token UUID NOT NULL,
    command_name TEXT NOT NULL,
    subject_name TEXT NOT NULL,
    command_version BIGINT NOT NULL,
    changed_value_objects JSONB NOT NULL DEFAULT '{}',
    result TEXT NOT NULL,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ NULL
)`, table),
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("create legacy outbox schema: %v", err)
		}
	}
}

func insertLegacyOutboxIntegrationRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, opts Options) *Envelope {
	t.Helper()
	event := newProducerTestEvent()
	event.AggregateID = uuid.New()
	event.BoundedContextName = "Legacy.Bounded"
	event.ContextName = "not.present.in.legacy.schema"
	event.MsVersion = 99
	event.ChangedValueObjects = map[string]any{
		"Profile": &producerTestVO{Text: "legacy Привет 😀", Number: 9223372036854775806},
	}
	envelope, err := NewDomainEventSerializer(opts).ToEnvelope(event)
	if err != nil {
		t.Fatalf("serialize legacy fixture: %v", err)
	}
	envelope.CreatedAt = time.Date(2024, time.March, 4, 15, 16, 17, 123456000, time.FixedZone("UTC+3", 3*60*60))
	query := fmt.Sprintf(`INSERT INTO %s
    (bounded_context, aggregate_id, version, correlation_token,
     command_name, subject_name, command_version,
     changed_value_objects, result, reason, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10, $11)`, qualifiedOutboxIntegrationName(opts))
	if _, err := pool.Exec(ctx, query,
		envelope.BoundedContext, envelope.AggregateID, envelope.Version, envelope.CorrelationToken,
		envelope.CommandName, envelope.SubjectName, envelope.CommandVersion,
		envelope.ChangedValueObjectsJSON, envelope.Result, envelope.Reason, envelope.CreatedAt,
	); err != nil {
		t.Fatalf("insert legacy outbox fixture: %v", err)
	}
	return envelope
}

func assertCurrentOutboxIntegrationColumns(t *testing.T, ctx context.Context, pool *pgxpool.Pool, opts Options) {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT column_name, data_type, is_nullable
FROM information_schema.columns
WHERE table_schema = $1 AND table_name = $2
  AND column_name IN ('context_name', 'microservice_version', 'changed_value_objects', 'created_at')`, opts.SchemaName, opts.TableName)
	if err != nil {
		t.Fatalf("query migrated outbox columns: %v", err)
	}
	defer rows.Close()
	type column struct{ dataType, nullable string }
	got := make(map[string]column)
	for rows.Next() {
		var name string
		var value column
		if err := rows.Scan(&name, &value.dataType, &value.nullable); err != nil {
			t.Fatalf("scan migrated outbox column: %v", err)
		}
		got[name] = value
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate migrated outbox columns: %v", err)
	}
	want := map[string]column{
		"context_name":          {dataType: "text", nullable: "YES"},
		"microservice_version":  {dataType: "integer", nullable: "YES"},
		"changed_value_objects": {dataType: "jsonb", nullable: "NO"},
		"created_at":            {dataType: "timestamp with time zone", nullable: "NO"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outbox columns = %#v, want %#v", got, want)
	}
}

func assertLegacyOutboxIntegrationRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, opts Options, want *Envelope) {
	t.Helper()
	qualified := qualifiedOutboxIntegrationName(opts)
	var nullableContext sql.NullString
	var nullableMSVersion sql.NullInt64
	if err := pool.QueryRow(ctx, "SELECT context_name, microservice_version FROM "+qualified+" WHERE aggregate_id = $1", want.AggregateID).
		Scan(&nullableContext, &nullableMSVersion); err != nil {
		t.Fatalf("scan nullable legacy columns: %v", err)
	}
	if nullableContext.Valid || nullableMSVersion.Valid {
		t.Fatalf("legacy columns = (%#v, %#v), want preserved NULLs", nullableContext, nullableMSVersion)
	}

	// This is the consumer handoff read rule: scan the new columns as nullable
	// (or use COALESCE), default context to bounded_context and MS version to 0.
	// Legacy reason is nullable as well and defaults to an empty string.
	query := `SELECT bounded_context, COALESCE(context_name, bounded_context), aggregate_id, version,
       correlation_token, command_name, subject_name, command_version,
       changed_value_objects, COALESCE(microservice_version, 0), result,
       COALESCE(reason, ''), created_at
FROM ` + qualified + ` WHERE aggregate_id = $1`
	var got Envelope
	if err := pool.QueryRow(ctx, query, want.AggregateID).Scan(
		&got.BoundedContext, &got.ContextName, &got.AggregateID, &got.Version,
		&got.CorrelationToken, &got.CommandName, &got.SubjectName, &got.CommandVersion,
		&got.ChangedValueObjectsJSON, &got.MsVersion, &got.Result, &got.Reason, &got.CreatedAt,
	); err != nil {
		t.Fatalf("read legacy row with defaults: %v", err)
	}
	if got.ContextName != want.BoundedContext || got.MsVersion != 0 {
		t.Errorf("legacy defaults = (ContextName=%q, MsVersion=%d), want (%q, 0)", got.ContextName, got.MsVersion, want.BoundedContext)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("legacy CreatedAt = %v, want %v", got.CreatedAt, want.CreatedAt)
	}
	decoded, err := NewDomainEventSerializer(opts).FromEnvelope(&got)
	if err != nil {
		t.Fatalf("deserialize legacy row with defaults: %v", err)
	}
	profile, ok := decoded.ChangedValueObjects["Profile"].(*producerTestVO)
	if !ok {
		t.Fatalf("legacy VO type = %T, want *producerTestVO", decoded.ChangedValueObjects["Profile"])
	}
	if profile.Text != "legacy Привет 😀" || profile.Number != 9223372036854775806 {
		t.Errorf("legacy VO = %#v, want preserved Unicode/int64", profile)
	}
	if decoded.Ver != want.Version || decoded.Command.Ver != want.CommandVersion {
		t.Errorf("legacy versions = (%d, %d), want (%d, %d)", decoded.Ver, decoded.Command.Ver, want.Version, want.CommandVersion)
	}
}

func readCurrentOutboxIntegrationEnvelope(t *testing.T, ctx context.Context, pool *pgxpool.Pool, qualified string, aggregateID uuid.UUID) *Envelope {
	t.Helper()
	query := `SELECT bounded_context, context_name, aggregate_id, version,
       correlation_token, command_name, subject_name, command_version,
       changed_value_objects, microservice_version, result, reason, created_at
FROM ` + qualified + ` WHERE aggregate_id = $1`
	var envelope Envelope
	var contextName sql.NullString
	var msVersion sql.NullInt64
	var reason sql.NullString
	if err := pool.QueryRow(ctx, query, aggregateID).Scan(
		&envelope.BoundedContext, &contextName, &envelope.AggregateID, &envelope.Version,
		&envelope.CorrelationToken, &envelope.CommandName, &envelope.SubjectName, &envelope.CommandVersion,
		&envelope.ChangedValueObjectsJSON, &msVersion, &envelope.Result, &reason, &envelope.CreatedAt,
	); err != nil {
		t.Fatalf("read published envelope: %v", err)
	}
	if !contextName.Valid || !msVersion.Valid {
		t.Fatalf("published context/MS version = (%#v, %#v), want non-NULL", contextName, msVersion)
	}
	envelope.ContextName = contextName.String
	envelope.MsVersion = int(msVersion.Int64)
	if reason.Valid {
		envelope.Reason = reason.String
	}
	return &envelope
}

func countOutboxIntegrationRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, qualified string, aggregateID uuid.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM "+qualified+" WHERE aggregate_id = $1", aggregateID).Scan(&count); err != nil {
		t.Fatalf("count outbox rows: %v", err)
	}
	return count
}

func countOutboxIntegrationRowsTx(t *testing.T, ctx context.Context, tx pgx.Tx, qualified string, aggregateID uuid.UUID) int {
	t.Helper()
	var count int
	if err := tx.QueryRow(ctx, "SELECT COUNT(*) FROM "+qualified+" WHERE aggregate_id = $1", aggregateID).Scan(&count); err != nil {
		t.Fatalf("count transactional outbox rows: %v", err)
	}
	return count
}

func countStateIntegrationRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, qualified string, id uuid.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM "+qualified+" WHERE id = $1", id).Scan(&count); err != nil {
		t.Fatalf("count caller state rows: %v", err)
	}
	return count
}

func qualifiedOutboxIntegrationName(opts Options) string {
	return pgx.Identifier{opts.SchemaName, opts.TableName}.Sanitize()
}

func newOutboxIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DTF_TEST_POSTGRES")
	if dsn == "" {
		dsn = defaultOutboxIntegrationPostgresDSN
	}
	adminConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DTF_TEST_POSTGRES: %v", err)
	}
	if strings.EqualFold(adminConfig.Database, "Chat") {
		t.Fatal("refusing to use the existing Chat database as an integration admin connection")
	}

	connectCtx, connectCancel := context.WithTimeout(context.Background(), 15*time.Second)
	admin, err := pgx.ConnectConfig(connectCtx, adminConfig)
	connectCancel()
	if err != nil {
		t.Fatalf("real PostgreSQL is required for outbox integration tests (no skip): %v", err)
	}
	databaseName := "dtf_go_outbox_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quotedDatabase := pgx.Identifier{databaseName}.Sanitize()
	createCtx, createCancel := context.WithTimeout(context.Background(), 20*time.Second)
	_, err = admin.Exec(createCtx, "CREATE DATABASE "+quotedDatabase)
	createCancel()
	if err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create disposable outbox database %s: %v", databaseName, err)
	}

	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP DATABASE "+quotedDatabase+" WITH (FORCE)"); err != nil {
			t.Errorf("drop disposable outbox database %s: %v", databaseName, err)
			_ = admin.Close(cleanupCtx)
			return
		}
		var exists bool
		if err := admin.QueryRow(cleanupCtx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", databaseName).Scan(&exists); err != nil {
			t.Errorf("verify disposable outbox database cleanup for %s: %v", databaseName, err)
		} else if exists {
			t.Errorf("disposable outbox database %s still exists after DROP DATABASE FORCE", databaseName)
		} else {
			t.Logf("dropped and verified disposable outbox database %s", databaseName)
		}
		if err := admin.Close(cleanupCtx); err != nil {
			t.Errorf("close outbox integration admin connection: %v", err)
		}
	})

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse outbox integration pool DSN: %v", err)
	}
	poolConfig.ConnConfig.Database = databaseName
	poolConfig.MaxConns = 8
	pool, err = pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		t.Fatalf("create outbox integration pool: %v", err)
	}
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = pool.Ping(pingCtx)
	pingCancel()
	if err != nil {
		t.Fatalf("ping disposable outbox database %s (no skip): %v", databaseName, err)
	}
	t.Logf("using disposable outbox database %s", databaseName)
	return pool
}
