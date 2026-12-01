package postgres

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"
	"github.com/google/uuid"
)

func TestDefaultOptionsRetainGoLegacyNaming(t *testing.T) {
	opts := DefaultOptions()
	if opts.NamingMode != GoLegacy {
		t.Fatalf("default naming mode = %v, want GoLegacy", opts.NamingMode)
	}
	if opts.SchemaName != "commands" {
		t.Fatalf("default schema = %q, want commands", opts.SchemaName)
	}
	if opts.Strategy != commandrepository.FullEventSourcing {
		t.Fatalf("default strategy = %v, want FullEventSourcing", opts.Strategy)
	}

	names, err := opts.eventStoreNames()
	if err != nil {
		t.Fatalf("legacy names: %v", err)
	}
	if names.domainEvents != `"commands"."domain_events"` {
		t.Fatalf("legacy DomainEvents relation = %q", names.domainEvents)
	}
	if names.changedValueObjects != `"changed_value_objects"` {
		t.Fatalf("legacy changed JSON column = %q", names.changedValueObjects)
	}
}

func TestDotNetV1UsesQuotedPascalCaseNames(t *testing.T) {
	opts := DefaultOptions()
	opts.NamingMode = DotNetV1
	opts.SchemaName = "Commands"

	names, err := opts.eventStoreNames()
	if err != nil {
		t.Fatalf(".NET names: %v", err)
	}

	checks := map[string][2]string{
		"schema":         {names.schema, `"Commands"`},
		"events":         {names.domainEvents, `"Commands"."DomainEvents"`},
		"snapshots":      {names.snapshots, `"Commands"."Snapshots"`},
		"states":         {names.aggregateStates, `"Commands"."AggregateStates"`},
		"id":             {names.id, `"Id"`},
		"changed JSON":   {names.changedValueObjects, `"ChangedValueObjectsJson"`},
		"aggregate JSON": {names.aggregateJSON, `"AggregateJson"`},
		"created at":     {names.createdAt, `"CreatedAt"`},
		"updated at":     {names.updatedAt, `"UpdatedAt"`},
	}
	for label, check := range checks {
		if check[0] != check[1] {
			t.Errorf("%s name = %q, want %q", label, check[0], check[1])
		}
	}
}

func TestUnsafeSchemaNamesAreRejectedBeforeDatabaseAccess(t *testing.T) {
	unsafeNames := []string{
		"",
		" commands",
		"commands ",
		"commands.events",
		`commands"; DROP SCHEMA public CASCADE; --`,
		"commands-events",
		"команды",
		strings.Repeat("x", 64),
	}

	for _, schema := range unsafeNames {
		t.Run(schema, func(t *testing.T) {
			opts := DefaultOptions()
			opts.SchemaName = schema
			if _, err := opts.eventStoreNames(); err == nil {
				t.Fatal("eventStoreNames accepted an unsafe schema identifier")
			}

			repo := NewFullEventSourcingRepository(nil, opts, testLogger())
			err := repo.SaveEvent(context.Background(), &DomainEventEntry{
				ID:                      uuid.New(),
				Version:                 1,
				ChangedValueObjectsJSON: "{}",
			})
			if err == nil {
				t.Fatal("SaveEvent reached the database with an unsafe schema identifier")
			}
			if err := InitializeSchema(context.Background(), nil, opts, testLogger()); err == nil {
				t.Fatal("InitializeSchema reached the database with an unsafe schema identifier")
			}
		})
	}
}

func TestUnknownNamingModeIsRejected(t *testing.T) {
	opts := DefaultOptions()
	opts.NamingMode = SchemaNamingMode(99)
	if _, err := opts.eventStoreNames(); err == nil {
		t.Fatal("unknown naming mode was accepted")
	}
}

func TestNilEventReturnsError(t *testing.T) {
	repo := NewFullEventSourcingRepository(nil, DefaultOptions(), testLogger())
	if err := repo.SaveEvent(context.Background(), nil); err == nil {
		t.Fatal("SaveEvent(nil) returned nil")
	}
	if err := repo.SaveEventExpected(context.Background(), nil, 0); err == nil {
		t.Fatal("SaveEventExpected(nil) returned nil")
	}
}

type failingEventRows struct {
	remaining int
	err       error
}

func (r *failingEventRows) Next() bool {
	if r.remaining == 0 {
		return false
	}
	r.remaining--
	return true
}

func (r *failingEventRows) Scan(...any) error { return nil }
func (r *failingEventRows) Err() error        { return r.err }

func TestEventRowsErrorIsReturned(t *testing.T) {
	iterationErr := errors.New("network failure while iterating")
	entries, err := scanDomainEventRows(&failingEventRows{remaining: 1, err: iterationErr})
	if !errors.Is(err, iterationErr) {
		t.Fatalf("scanDomainEventRows error = %v, want wrapped rows.Err", err)
	}
	if entries != nil {
		t.Fatalf("entries = %#v, want nil after rows.Err", entries)
	}
}

func TestVersionConflictSupportsErrorsIsAndAs(t *testing.T) {
	id := uuid.New()
	conflict := &VersionConflictError{ID: id, ExpectedVersion: 10, ActualVersion: 20}
	wrapped := errors.Join(errors.New("append failed"), conflict)
	if !errors.Is(wrapped, ErrVersionConflict) {
		t.Fatal("errors.Is did not find ErrVersionConflict")
	}
	var typed *VersionConflictError
	if !errors.As(wrapped, &typed) {
		t.Fatal("errors.As did not find VersionConflictError")
	}
	if typed.ID != id || typed.ExpectedVersion != 10 || typed.ActualVersion != 20 {
		t.Fatalf("conflict details = %#v", typed)
	}
}

var (
	_ EventStoreRepository                = (*FullEventSourcingRepository)(nil)
	_ ExpectedVersionEventStoreRepository = (*FullEventSourcingRepository)(nil)
	_ EventHistoryRepository              = (*FullEventSourcingRepository)(nil)
	_ EventStoreRepository                = (*SnapshotRepository)(nil)
	_ ExpectedVersionEventStoreRepository = (*SnapshotRepository)(nil)
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
