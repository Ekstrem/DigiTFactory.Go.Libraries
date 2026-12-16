package redis

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestVersionedStoreAtomicUpsertRejectsOldAndSameVersionPayloads(t *testing.T) {
	client := newFakeRedisClient()
	store, err := newVersionedReadModelStore(
		client,
		Options{KeyPrefix: "readmodel:", TTL: 1500 * time.Millisecond},
		"Message",
		func(model testReadModel) uuid.UUID { return model.ID },
		func(model testReadModel) int64 { return model.Version },
		nil,
	)
	if err != nil {
		t.Fatalf("newVersionedReadModelStore: %v", err)
	}
	id := uuid.New()
	key := modelKey("readmodel:", "Message", id)
	writes := []testReadModel{
		{ID: id, Version: 10, Text: "winner"},
		{ID: id, Version: 9, Text: "old after new"},
		{ID: id, Version: 10, Text: "same-version replacement"},
	}
	for _, model := range writes {
		if err := store.UpsertAsync(context.Background(), model); err != nil {
			t.Fatalf("UpsertAsync(version=%d): %v", model.Version, err)
		}
	}
	var stored testReadModel
	if err := json.Unmarshal([]byte(client.data(key)), &stored); err != nil {
		t.Fatalf("stored JSON: %v", err)
	}
	if !reflect.DeepEqual(stored, writes[0]) {
		t.Fatalf("stored model = %#v, want original winner %#v", stored, writes[0])
	}
	client.mu.Lock()
	calls := append([]fakeEvalCall(nil), client.evalCalls...)
	setCalls := len(client.setCalls)
	ttl := client.expirations[key]
	client.mu.Unlock()
	if setCalls != 0 {
		t.Fatalf("versioned store used SET %d times; want one atomic EVAL per write", setCalls)
	}
	if len(calls) != len(writes) {
		t.Fatalf("EVAL calls = %d, want %d", len(calls), len(writes))
	}
	for i, call := range calls {
		if call.script != versionedUpsertScript || !reflect.DeepEqual(call.keys, []string{key}) {
			t.Errorf("EVAL call %d used wrong script or keys: %#v", i, call)
		}
		if len(call.args) != 3 || call.args[2] != int64(1500) {
			t.Errorf("EVAL call %d args = %#v, want version, JSON, TTL=1500ms", i, call.args)
		}
	}
	if ttl != 1500*time.Millisecond {
		t.Fatalf("stored TTL = %v, want 1.5s", ttl)
	}
}

func TestVersionedStoreAcceptsOnlyStrictlyNewerBoundaryVersion(t *testing.T) {
	client := newFakeRedisClient()
	store, err := newVersionedReadModelStore(
		client,
		Options{KeyPrefix: "p:"},
		"M",
		func(model testReadModel) uuid.UUID { return model.ID },
		func(model testReadModel) int64 { return model.Version },
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	key := modelKey("p:", "M", id)
	for _, model := range []testReadModel{
		{ID: id, Version: 1<<63 - 2, Text: "almost max"},
		{ID: id, Version: 1<<63 - 2, Text: "same"},
		{ID: id, Version: 1<<63 - 1, Text: "max"},
		{ID: id, Version: -1 << 63, Text: "minimum stale"},
	} {
		if err := store.UpsertAsync(context.Background(), model); err != nil {
			t.Fatalf("UpsertAsync(version=%d): %v", model.Version, err)
		}
	}
	var stored testReadModel
	if err := json.Unmarshal([]byte(client.data(key)), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Version != 1<<63-1 || stored.Text != "max" {
		t.Fatalf("stored model = %#v, want maximum-version winner", stored)
	}
	client.mu.Lock()
	_, hasExpiration := client.expirations[key]
	client.mu.Unlock()
	if hasExpiration {
		t.Fatal("zero Options.TTL did not persist the key without expiration")
	}
}

func TestVersionedStoreSubMillisecondTTLRoundsUpInsteadOfDeleting(t *testing.T) {
	client := newFakeRedisClient()
	store, err := newVersionedReadModelStore(client, Options{KeyPrefix: "p:", TTL: time.Microsecond}, "M",
		func(model testReadModel) uuid.UUID { return model.ID }, func(model testReadModel) int64 { return model.Version }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertAsync(context.Background(), testReadModel{ID: uuid.New(), Version: 1}); err != nil {
		t.Fatal(err)
	}
	client.mu.Lock()
	defer client.mu.Unlock()
	if got := client.evalCalls[0].args[2]; got != int64(1) {
		t.Fatalf("PEXPIRE argument = %#v, want 1ms", got)
	}
}

func TestVersionedStoreErrorsAndCancellation(t *testing.T) {
	client := newFakeRedisClient()
	store, err := newVersionedReadModelStore(client, Options{KeyPrefix: "p:"}, "M",
		func(model testReadModel) uuid.UUID { return model.ID }, func(model testReadModel) int64 { return model.Version }, nil)
	if err != nil {
		t.Fatal(err)
	}
	evalErr := errors.New("EVAL unavailable")
	client.evalErr = evalErr
	if err := store.UpsertAsync(context.Background(), testReadModel{ID: uuid.New(), Version: 1}); !errors.Is(err, evalErr) {
		t.Fatalf("UpsertAsync error = %v, want wrapped EVAL error", err)
	}
	client.evalErr = nil
	unexpected := int64(7)
	client.evalResult = &unexpected
	// The fake returns its forced result only for an applied write.
	if err := store.UpsertAsync(context.Background(), testReadModel{ID: uuid.New(), Version: 1}); err == nil {
		t.Fatal("UpsertAsync accepted an unknown Lua result")
	}
	client.evalResult = nil

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := client.callCount()
	if err := store.UpsertAsync(ctx, testReadModel{ID: uuid.New(), Version: 2}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled UpsertAsync error = %v, want context.Canceled", err)
	}
	if err := store.DeleteAsync(ctx, uuid.New()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled DeleteAsync error = %v, want context.Canceled", err)
	}
	if got := client.callCount(); got != before {
		t.Fatalf("canceled writes made Redis calls: before=%d after=%d", before, got)
	}
}

func TestVersionedStorePhysicalDelete(t *testing.T) {
	client := newFakeRedisClient()
	store, err := newVersionedReadModelStore(client, Options{KeyPrefix: "p:"}, "M",
		func(model testReadModel) uuid.UUID { return model.ID }, func(model testReadModel) int64 { return model.Version }, nil)
	if err != nil {
		t.Fatal(err)
	}
	model := testReadModel{ID: uuid.New(), Version: 5, Text: "temporary"}
	if err := store.UpsertAsync(context.Background(), model); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteAsync(context.Background(), model.ID); err != nil {
		t.Fatalf("DeleteAsync: %v", err)
	}
	key := modelKey("p:", "M", model.ID)
	client.mu.Lock()
	_, exists := client.hashes[key]
	client.mu.Unlock()
	if exists {
		t.Fatal("DeleteAsync left a value or tombstone; physical delete contract changed")
	}
	// This explicit replay demonstrates why physical deletion is not RS-010.
	model.Version = 4
	model.Text = "late stale replay"
	if err := store.UpsertAsync(context.Background(), model); err != nil {
		t.Fatal(err)
	}
	if client.data(key) == "" {
		t.Fatal("expected physical delete limitation: stale replay recreated the key")
	}
}

func TestLegacyStoreAndTypedAdapterRetainUnversionedBehavior(t *testing.T) {
	client := newFakeRedisClient()
	legacy := newLegacyReadModelStore(client, "legacy:", nil)
	adapter := NewLegacyReadModelStore[testReadModel](legacy, func(model testReadModel) uuid.UUID { return model.ID })
	id := uuid.New()
	for _, model := range []testReadModel{
		{ID: id, Version: 2, Text: "new"},
		{ID: id, Version: 1, Text: "legacy stale overwrite"},
	} {
		if err := adapter.UpsertAsync(context.Background(), model); err != nil {
			t.Fatalf("legacy UpsertAsync: %v", err)
		}
	}
	var stored testReadModel
	if err := json.Unmarshal([]byte(client.data("legacy:"+id.String())), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Version != 1 || stored.Text != "legacy stale overwrite" {
		t.Fatalf("legacy store = %#v, want last-writer-wins", stored)
	}
	if err := adapter.DeleteAsync(context.Background(), id); err != nil {
		t.Fatalf("legacy DeleteAsync with nil logger: %v", err)
	}
	if _, err := newLegacyReadRepository[testReadModel](client, "legacy:", nil).GetByIDAsync(context.Background(), id); err == nil {
		t.Fatal("legacy physical delete left the model readable")
	}
}

func TestLegacyAdapterValidatesDependencies(t *testing.T) {
	legacy := newLegacyReadModelStore(newFakeRedisClient(), "p:", nil)
	withoutID := NewLegacyReadModelStore[testReadModel](legacy, nil)
	if err := withoutID.UpsertAsync(context.Background(), testReadModel{}); err == nil {
		t.Fatal("legacy adapter accepted a nil ID callback")
	}
	withoutStore := NewLegacyReadModelStore[testReadModel](nil, func(model testReadModel) uuid.UUID { return model.ID })
	if err := withoutStore.UpsertAsync(context.Background(), testReadModel{}); err == nil {
		t.Fatal("legacy adapter accepted a nil store")
	}
	if err := withoutStore.DeleteAsync(context.Background(), uuid.New()); err == nil {
		t.Fatal("legacy adapter delete accepted a nil store")
	}
}

func TestStoreMarshalErrorsPrecedeRedisAccess(t *testing.T) {
	client := newFakeRedisClient()
	legacy := newLegacyReadModelStore(client, "p:", nil)
	if err := legacy.UpsertAsync(context.Background(), uuid.New(), make(chan int)); err == nil {
		t.Fatal("legacy UpsertAsync accepted an unsupported JSON value")
	}
	if client.callCount() != 0 {
		t.Fatalf("marshal failure made %d Redis calls, want 0", client.callCount())
	}
}
