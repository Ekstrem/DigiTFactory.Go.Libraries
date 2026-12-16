//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultIntegrationPostgresDSN = "postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable"

type integrationNamingCase struct {
	name   string
	mode   SchemaNamingMode
	schema string
}

func integrationNamingCases() []integrationNamingCase {
	return []integrationNamingCase{
		{name: "GoLegacy", mode: GoLegacy, schema: "commands"},
		{name: "DotNetV1", mode: DotNetV1, schema: "Commands"},
	}
}

func TestIntegrationNamingModesRoundTripAndHistory(t *testing.T) {
	for _, tc := range integrationNamingCases() {
		t.Run(tc.name, func(t *testing.T) {
			pool := newIntegrationPool(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			opts := DefaultOptions()
			opts.NamingMode = tc.mode
			opts.SchemaName = tc.schema
			if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
				t.Fatalf("InitializeSchema: %v", err)
			}
			// Initialization is deliberately idempotent for an existing compatible schema.
			if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
				t.Fatalf("second InitializeSchema: %v", err)
			}
			if tc.mode == DotNetV1 {
				assertDotNetV1Schema(t, ctx, pool, tc.schema)
			}

			repo := NewFullEventSourcingRepository(pool, opts, testLogger())
			id := uuid.New()
			sharedCorrelation := uuid.New()
			first := &DomainEventEntry{
				ID:                      id,
				Version:                 11,
				CorrelationToken:        sharedCorrelation,
				BoundedContext:          "Chat",
				CommandName:             "Create🌍",
				SubjectName:             "Александр",
				ChangedValueObjectsJSON: `{"text":"Привет, мир 🌍","number":9223372036854775807}`,
				Result:                  "created",
				CreatedAt:               time.Time{},
			}
			third := &DomainEventEntry{
				ID:                      id,
				Version:                 33,
				CorrelationToken:        uuid.New(),
				BoundedContext:          "Chat",
				CommandName:             "Finish",
				SubjectName:             " subject with spaces ",
				ChangedValueObjectsJSON: `{"finished":true}`,
				Result:                  "",
				CreatedAt:               time.Date(2026, 12, 1, 12, 0, 0, 123456000, time.FixedZone("test", 3*60*60)),
			}
			if err := repo.SaveEvent(ctx, first); err != nil {
				t.Fatalf("SaveEvent first: %v", err)
			}
			if first.CreatedAt.IsZero() || first.CreatedAt.Location() != time.UTC {
				t.Fatalf("zero CreatedAt was not replaced with UTC now: %v", first.CreatedAt)
			}
			insertRawNullableEvent(t, ctx, pool, tc, id, 22, sharedCorrelation)
			if err := repo.SaveEvent(ctx, third); err != nil {
				t.Fatalf("SaveEvent third: %v", err)
			}

			entries, err := repo.GetByID(ctx, id)
			if err != nil {
				t.Fatalf("GetByID: %v", err)
			}
			assertEventVersions(t, entries, 11, 22, 33)
			for _, entry := range entries {
				if entry.CreatedAt.IsZero() || entry.CreatedAt.Location() != time.UTC {
					t.Errorf("event %d CreatedAt = %v (%v), want non-zero UTC", entry.Version, entry.CreatedAt, entry.CreatedAt.Location())
				}
			}
			if entries[1].ChangedValueObjectsJSON != "" || entries[1].Result != "" {
				t.Errorf("SQL NULL fields scanned as changed=%q result=%q, want empty compatibility strings", entries[1].ChangedValueObjectsJSON, entries[1].Result)
			}

			decoder := json.NewDecoder(strings.NewReader(entries[0].ChangedValueObjectsJSON))
			decoder.UseNumber()
			var changed map[string]any
			if err := decoder.Decode(&changed); err != nil {
				t.Fatalf("decode JSONB round trip: %v", err)
			}
			if changed["text"] != "Привет, мир 🌍" {
				t.Errorf("Unicode JSONB value = %#v", changed["text"])
			}
			if number, ok := changed["number"].(json.Number); !ok || number.String() != "9223372036854775807" {
				t.Errorf("int64 JSONB value = %#v (%T), want exact 9223372036854775807", changed["number"], changed["number"])
			}

			exact, err := repo.GetByIDAndVersion(ctx, id, 22)
			if err != nil {
				t.Fatalf("GetByIDAndVersion exact raw lookup: %v", err)
			}
			if exact.Version != 22 || exact.ChangedValueObjectsJSON != "" || exact.Result != "" {
				t.Errorf("exact version 22 = %#v", exact)
			}
			if _, err := repo.GetByIDAndVersion(ctx, id, 23); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("exact lookup for absent version 23 error = %v, want pgx.ErrNoRows", err)
			}

			history, err := repo.GetByIDThroughVersion(ctx, id, 22)
			if err != nil {
				t.Fatalf("GetByIDThroughVersion(22): %v", err)
			}
			assertEventVersions(t, history, 11, 22)
			history, err = repo.GetByIDThroughVersion(ctx, id, 1)
			if err != nil {
				t.Fatalf("GetByIDThroughVersion(1): %v", err)
			}
			assertEventVersions(t, history)

			byCorrelation, err := repo.GetByCorrelationToken(ctx, sharedCorrelation)
			if err != nil {
				t.Fatalf("GetByCorrelationToken: %v", err)
			}
			if byCorrelation.Version != 11 {
				t.Errorf("duplicate correlation lookup selected version %d, want deterministic lowest version 11", byCorrelation.Version)
			}

			count, err := repo.GetEventCount(ctx, id)
			if err != nil || count != 3 {
				t.Errorf("GetEventCount = %d, %v; want 3", count, err)
			}
		})
	}
}

func TestIntegrationSaveEventExpectedRaceAndRollback(t *testing.T) {
	for _, tc := range integrationNamingCases() {
		t.Run(tc.name, func(t *testing.T) {
			pool := newIntegrationPool(t)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()

			opts := DefaultOptions()
			opts.NamingMode = tc.mode
			opts.SchemaName = tc.schema
			if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
				t.Fatalf("InitializeSchema: %v", err)
			}
			repo := NewFullEventSourcingRepository(pool, opts, testLogger())
			id := uuid.New()
			initial := integrationEvent(id, 10)
			if err := repo.SaveEventExpected(ctx, initial, 0); err != nil {
				t.Fatalf("initial append at MAX(version)=0: %v", err)
			}

			contenders := []*DomainEventEntry{integrationEvent(id, 20), integrationEvent(id, 30)}
			start := make(chan struct{})
			type result struct {
				index int
				err   error
			}
			results := make(chan result, len(contenders))
			for i, entry := range contenders {
				go func() {
					<-start
					results <- result{index: i, err: repo.SaveEventExpected(ctx, entry, 10)}
				}()
			}
			close(start)

			var successIndex = -1
			var conflict *VersionConflictError
			for range contenders {
				select {
				case result := <-results:
					if result.err == nil {
						if successIndex != -1 {
							t.Fatal("both concurrent expected-version appends succeeded")
						}
						successIndex = result.index
						continue
					}
					if !errors.Is(result.err, ErrVersionConflict) {
						t.Fatalf("concurrent append error = %v, want ErrVersionConflict", result.err)
					}
					if !errors.As(result.err, &conflict) {
						t.Fatalf("concurrent append error = %T %v, want VersionConflictError", result.err, result.err)
					}
				case <-ctx.Done():
					t.Fatalf("expected-version race did not finish: %v", ctx.Err())
				}
			}
			if successIndex == -1 || conflict == nil {
				t.Fatalf("race outcome successIndex=%d conflict=%#v, want one of each", successIndex, conflict)
			}
			winner := contenders[successIndex]
			if conflict.ID != id || conflict.ExpectedVersion != 10 || conflict.ActualVersion != winner.Version {
				t.Errorf("conflict = %#v, winning version = %d", conflict, winner.Version)
			}

			entries, err := repo.GetByID(ctx, id)
			if err != nil {
				t.Fatalf("GetByID after race: %v", err)
			}
			assertEventVersions(t, entries, 10, winner.Version)

			badJSON := integrationEvent(id, winner.Version+1)
			badJSON.ChangedValueObjectsJSON = "{"
			if err := repo.SaveEventExpected(ctx, badJSON, winner.Version); err == nil {
				t.Fatal("invalid JSONB append unexpectedly succeeded")
			} else if errors.Is(err, ErrVersionConflict) {
				t.Fatalf("invalid JSONB append returned version conflict instead of insert error: %v", err)
			}
			assertIntegrationEventCount(t, ctx, repo, id, 2)

			// The failed insert must roll back its transaction and release the advisory lock.
			afterRollback := integrationEvent(id, winner.Version+2)
			if err := repo.SaveEventExpected(ctx, afterRollback, winner.Version); err != nil {
				t.Fatalf("append after rollback: %v", err)
			}
			assertIntegrationEventCount(t, ctx, repo, id, 3)

			stale := integrationEvent(id, afterRollback.Version+1)
			err = repo.SaveEventExpected(ctx, stale, 10)
			if !errors.Is(err, ErrVersionConflict) {
				t.Fatalf("stale expected-version error = %v, want ErrVersionConflict", err)
			}
			var staleConflict *VersionConflictError
			if !errors.As(err, &staleConflict) || staleConflict.ActualVersion != afterRollback.Version {
				t.Errorf("stale conflict = %#v, want actual %d", staleConflict, afterRollback.Version)
			}
			assertIntegrationEventCount(t, ctx, repo, id, 3)
		})
	}
}

func integrationEvent(id uuid.UUID, version int64) *DomainEventEntry {
	return &DomainEventEntry{
		ID:                      id,
		Version:                 version,
		CorrelationToken:        uuid.New(),
		BoundedContext:          "Chat",
		CommandName:             "Append",
		SubjectName:             "integration",
		ChangedValueObjectsJSON: fmt.Sprintf(`{"version":%d}`, version),
		Result:                  "ok",
	}
}

func insertRawNullableEvent(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tc integrationNamingCase, id uuid.UUID, version int64, correlation uuid.UUID) {
	t.Helper()
	query := `INSERT INTO commands.domain_events
		(id, version, correlation_token, bounded_context, command_name, subject_name, changed_value_objects, result, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NULL, NULL, $7)`
	if tc.mode == DotNetV1 {
		query = `INSERT INTO "Commands"."DomainEvents"
			("Id", "Version", "CorrelationToken", "BoundedContext", "CommandName", "SubjectName", "ChangedValueObjectsJson", "Result", "CreatedAt")
			VALUES ($1, $2, $3, $4, $5, $6, NULL, NULL, $7)`
	} else {
		// Some legacy installations predate the current NOT NULL DDL. Simulate
		// that readable legacy shape only inside this disposable database.
		if _, err := pool.Exec(ctx, `ALTER TABLE commands.domain_events
			ALTER COLUMN changed_value_objects DROP NOT NULL,
			ALTER COLUMN result DROP NOT NULL`); err != nil {
			t.Fatalf("prepare nullable legacy columns: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, query, id, version, correlation, "Chat", "RawDotNetCommand", "raw subject", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("raw nullable insert: %v", err)
	}
}

func assertEventVersions(t *testing.T, entries []DomainEventEntry, want ...int64) {
	t.Helper()
	got := make([]int64, len(entries))
	for i := range entries {
		got[i] = entries[i].Version
	}
	if len(got) != len(want) {
		t.Fatalf("event versions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event versions = %v, want %v", got, want)
		}
	}
}

func assertIntegrationEventCount(t *testing.T, ctx context.Context, repo *FullEventSourcingRepository, id uuid.UUID, want int) {
	t.Helper()
	got, err := repo.GetEventCount(ctx, id)
	if err != nil || got != want {
		t.Fatalf("event count = %d, %v; want %d", got, err, want)
	}
}

type columnContract struct {
	dataType  string
	maxLength int
	nullable  string
}

func assertDotNetV1Schema(t *testing.T, ctx context.Context, pool *pgxpool.Pool, schema string) {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT table_name, column_name, data_type,
		COALESCE(character_maximum_length, 0), is_nullable
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name IN ('DomainEvents', 'Snapshots', 'AggregateStates')
		ORDER BY table_name, ordinal_position`, schema)
	if err != nil {
		t.Fatalf("query information_schema.columns: %v", err)
	}
	defer rows.Close()

	gotColumns := make(map[string]columnContract)
	for rows.Next() {
		var table, column, dataType, nullable string
		var maxLength int
		if err := rows.Scan(&table, &column, &dataType, &maxLength, &nullable); err != nil {
			t.Fatalf("scan information_schema.columns: %v", err)
		}
		gotColumns[table+"."+column] = columnContract{dataType: dataType, maxLength: maxLength, nullable: nullable}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate information_schema.columns: %v", err)
	}

	wantColumns := map[string]columnContract{
		"DomainEvents.Id":                      {dataType: "uuid", nullable: "NO"},
		"DomainEvents.Version":                 {dataType: "bigint", nullable: "NO"},
		"DomainEvents.CorrelationToken":        {dataType: "uuid", nullable: "NO"},
		"DomainEvents.BoundedContext":          {dataType: "character varying", maxLength: 256, nullable: "NO"},
		"DomainEvents.CommandName":             {dataType: "character varying", maxLength: 256, nullable: "NO"},
		"DomainEvents.SubjectName":             {dataType: "character varying", maxLength: 256, nullable: "NO"},
		"DomainEvents.ChangedValueObjectsJson": {dataType: "jsonb", nullable: "YES"},
		"DomainEvents.Result":                  {dataType: "character varying", maxLength: 1024, nullable: "YES"},
		"DomainEvents.CreatedAt":               {dataType: "timestamp with time zone", nullable: "NO"},
		"Snapshots.Id":                         {dataType: "uuid", nullable: "NO"},
		"Snapshots.Version":                    {dataType: "bigint", nullable: "NO"},
		"Snapshots.AggregateJson":              {dataType: "jsonb", nullable: "NO"},
		"Snapshots.CreatedAt":                  {dataType: "timestamp with time zone", nullable: "NO"},
		"AggregateStates.Id":                   {dataType: "uuid", nullable: "NO"},
		"AggregateStates.Version":              {dataType: "bigint", nullable: "NO"},
		"AggregateStates.AggregateJson":        {dataType: "jsonb", nullable: "NO"},
		"AggregateStates.UpdatedAt":            {dataType: "timestamp with time zone", nullable: "NO"},
	}
	if !reflect.DeepEqual(gotColumns, wantColumns) {
		t.Errorf(".NET columns mismatch\n got: %#v\nwant: %#v", gotColumns, wantColumns)
	}

	rows, err = pool.Query(ctx, `SELECT tc.table_name, tc.constraint_name,
		string_agg(kcu.column_name, ',' ORDER BY kcu.ordinal_position)
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON tc.constraint_catalog = kcu.constraint_catalog
		 AND tc.constraint_schema = kcu.constraint_schema
		 AND tc.constraint_name = kcu.constraint_name
		WHERE tc.constraint_schema = $1 AND tc.constraint_type = 'PRIMARY KEY'
		GROUP BY tc.table_name, tc.constraint_name`, schema)
	if err != nil {
		t.Fatalf("query primary keys: %v", err)
	}
	defer rows.Close()
	gotPKs := make(map[string][2]string)
	for rows.Next() {
		var table, constraint, columns string
		if err := rows.Scan(&table, &constraint, &columns); err != nil {
			t.Fatalf("scan primary keys: %v", err)
		}
		gotPKs[table] = [2]string{constraint, columns}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate primary keys: %v", err)
	}
	wantPKs := map[string][2]string{
		"DomainEvents":    {"PK_DomainEvents", "Id,Version"},
		"Snapshots":       {"PK_Snapshots", "Id,Version"},
		"AggregateStates": {"PK_AggregateStates", "Id"},
	}
	if !reflect.DeepEqual(gotPKs, wantPKs) {
		t.Errorf(".NET primary keys mismatch: got %v want %v", gotPKs, wantPKs)
	}

	rows, err = pool.Query(ctx, `SELECT indexname, indexdef FROM pg_indexes
		WHERE schemaname = $1 AND indexname IN
		('IX_DomainEvents_CorrelationToken', 'IX_DomainEvents_CreatedAt', 'IX_Snapshots_Id')`, schema)
	if err != nil {
		t.Fatalf("query explicit indexes: %v", err)
	}
	defer rows.Close()
	gotIndexes := make(map[string]string)
	for rows.Next() {
		var name, definition string
		if err := rows.Scan(&name, &definition); err != nil {
			t.Fatalf("scan explicit indexes: %v", err)
		}
		gotIndexes[name] = definition
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate explicit indexes: %v", err)
	}
	wantIndexes := map[string]string{
		"IX_DomainEvents_CorrelationToken": `CREATE INDEX "IX_DomainEvents_CorrelationToken" ON "Commands"."DomainEvents" USING btree ("CorrelationToken")`,
		"IX_DomainEvents_CreatedAt":        `CREATE INDEX "IX_DomainEvents_CreatedAt" ON "Commands"."DomainEvents" USING btree ("CreatedAt")`,
		"IX_Snapshots_Id":                  `CREATE INDEX "IX_Snapshots_Id" ON "Commands"."Snapshots" USING btree ("Id")`,
	}
	if !reflect.DeepEqual(gotIndexes, wantIndexes) {
		t.Errorf(".NET indexes mismatch\n got: %#v\nwant: %#v", gotIndexes, wantIndexes)
	}
}

func newIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DTF_TEST_POSTGRES")
	if dsn == "" {
		dsn = defaultIntegrationPostgresDSN
	}
	adminConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DTF_TEST_POSTGRES: %v", err)
	}
	if strings.EqualFold(adminConfig.Database, "Chat") {
		t.Fatal("refusing to use the existing Chat database as an integration admin connection")
	}

	admin, err := pgx.ConnectConfig(context.Background(), adminConfig)
	if err != nil {
		t.Fatalf("real PostgreSQL is required for integration tests (no skip): %v", err)
	}
	databaseName := "dtf_go_pg_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quotedDatabase := pgx.Identifier{databaseName}.Sanitize()
	createCtx, createCancel := context.WithTimeout(context.Background(), 20*time.Second)
	_, err = admin.Exec(createCtx, "CREATE DATABASE "+quotedDatabase)
	createCancel()
	if err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create disposable database %s: %v", databaseName, err)
	}

	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP DATABASE "+quotedDatabase+" WITH (FORCE)"); err != nil {
			t.Errorf("drop disposable database %s: %v", databaseName, err)
			_ = admin.Close(cleanupCtx)
			return
		}
		var exists bool
		if err := admin.QueryRow(cleanupCtx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", databaseName).Scan(&exists); err != nil {
			t.Errorf("verify disposable database cleanup for %s: %v", databaseName, err)
		} else if exists {
			t.Errorf("disposable database %s still exists after DROP DATABASE FORCE", databaseName)
		} else {
			t.Logf("dropped and verified disposable database %s", databaseName)
		}
		if err := admin.Close(cleanupCtx); err != nil {
			t.Errorf("close integration admin connection: %v", err)
		}
	})

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse integration pool DSN: %v", err)
	}
	poolConfig.ConnConfig.Database = databaseName
	poolConfig.MaxConns = 8
	pool, err = pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		t.Fatalf("create integration pool: %v", err)
	}
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = pool.Ping(pingCtx)
	pingCancel()
	if err != nil {
		t.Fatalf("ping disposable database %s (no skip): %v", databaseName, err)
	}
	t.Logf("using disposable database %s", databaseName)
	return pool
}
