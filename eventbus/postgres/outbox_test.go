package postgres

import (
	"context"
	"strings"
	"testing"
)

func TestInitializeOutboxRejectsUnsafeIdentifiersBeforeUsingPool(t *testing.T) {
	tests := []struct {
		name   string
		schema string
		table  string
	}{
		{name: "empty schema", schema: "", table: "events"},
		{name: "empty table", schema: "public", table: ""},
		{name: "schema injection", schema: `public"; DROP TABLE events; --`, table: "events"},
		{name: "table injection", schema: "public", table: `events; DROP TABLE important; --`},
		{name: "qualified table", schema: "public", table: "other.events"},
		{name: "quoted schema", schema: `"public"`, table: "events"},
		{name: "whitespace", schema: "public schema", table: "events"},
		{name: "oversized schema", schema: strings.Repeat("s", 64), table: "events"},
		{name: "oversized generated index", schema: "public", table: strings.Repeat("t", 57)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			opts := DefaultOptions()
			opts.SchemaName = test.schema
			opts.TableName = test.table
			// Validation must happen before the AutoCreateTable early return and
			// before any attempt to use the deliberately nil pool.
			opts.AutoCreateTable = false
			if err := InitializeOutbox(context.Background(), nil, opts, discardProducerLogger()); err == nil {
				t.Fatal("InitializeOutbox() error = nil for unsafe identifiers")
			}
		})
	}
}

func TestOutboxMigrationIsVersionedAndAdditive(t *testing.T) {
	opts := DefaultOptions()
	names, err := newOutboxNames(opts)
	if err != nil {
		t.Fatalf("newOutboxNames() error = %v", err)
	}
	migrations := outboxMigrations(names)
	if len(migrations) == 0 {
		t.Fatal("outboxMigrations() returned no migrations")
	}

	var found bool
	for _, migration := range migrations {
		if migration.version != 2 {
			continue
		}
		found = true
		if len(migration.statements) != 2 {
			t.Fatalf("version 2 statement count = %d, want 2", len(migration.statements))
		}
		joined := strings.Join(migration.statements, "\n")
		for _, fragment := range []string{
			`ALTER TABLE "public"."domain_events_outbox" ADD COLUMN IF NOT EXISTS context_name TEXT NULL`,
			`ALTER TABLE "public"."domain_events_outbox" ADD COLUMN IF NOT EXISTS microservice_version INTEGER NULL`,
		} {
			if !strings.Contains(joined, fragment) {
				t.Errorf("version 2 migration does not contain %q: %s", fragment, joined)
			}
		}
		for _, forbidden := range []string{"DROP ", "RENAME ", "SET NOT NULL", "USING ", "DELETE ", "UPDATE "} {
			if strings.Contains(strings.ToUpper(joined), forbidden) {
				t.Errorf("version 2 migration contains non-additive operation %q: %s", forbidden, joined)
			}
		}
	}
	if !found {
		t.Fatal("outboxMigrations() has no version 2 migration")
	}
}
