//go:build integration

package postgres

import (
	"bytes"
	"context"
	"sort"
	"testing"

	"github.com/google/uuid"
)

func TestIntegrationPostgresRebuildMatchesIncremental(t *testing.T) {
	pool := newIntegrationPool(t)
	ctx := context.Background()
	opts := DefaultOptions()
	opts.NamingMode = DotNetV1
	opts.SchemaName = "Commands"
	if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
		t.Fatalf("InitializeSchema: %v", err)
	}
	raw := NewFullEventSourcingRepository(pool, opts, testLogger())
	for _, entry := range rebuildTestEvents() {
		entry := entry
		if err := raw.SaveEvent(ctx, &entry); err != nil {
			t.Fatalf("SaveEvent(%s/%d): %v", entry.ID, entry.Version, err)
		}
	}

	ids := make(map[uuid.UUID]struct{})
	for _, entry := range rebuildTestEvents() {
		if entry.BoundedContext == "Chat" {
			ids[entry.ID] = struct{}{}
		}
	}
	var persisted []DomainEventEntry
	for id := range ids {
		entries, err := raw.GetByID(ctx, id)
		if err != nil {
			t.Fatalf("GetByID(%s): %v", id, err)
		}
		persisted = append(persisted, entries...)
	}
	sort.Slice(persisted, func(i, j int) bool {
		if comparison := bytes.Compare(persisted[i].ID[:], persisted[j].ID[:]); comparison != 0 {
			return comparison < 0
		}
		return persisted[i].Version < persisted[j].Version
	})

	incremental := newRebuildFakeProjector()
	for _, entry := range persisted {
		if err := incremental.Apply(ctx, entry); err != nil {
			t.Fatalf("incremental Apply: %v", err)
		}
	}
	reader, err := NewPostgresBatchEventReader(raw)
	if err != nil {
		t.Fatalf("NewPostgresBatchEventReader: %v", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		projector := newRebuildFakeProjector()
		service, err := NewRebuildService(reader, projector, RebuildConfig{BatchSize: 2, BoundedContext: "Chat"})
		if err != nil {
			t.Fatalf("NewRebuildService: %v", err)
		}
		if err := service.RebuildAsync(ctx); err != nil {
			t.Fatalf("RebuildAsync attempt %d: %v", attempt+1, err)
		}
		assertRebuildSnapshotsEqual(t, incremental.snapshot(), projector.snapshot())
	}
}
