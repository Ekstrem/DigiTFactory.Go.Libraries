package scylla

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

func contractID(model contractModel) uuid.UUID  { return model.ID }
func contractVersion(model contractModel) int64 { return model.Version }

func TestUpsertUsesCompletePhysicalKeyAndPreservesJSON(t *testing.T) {
	model := contractModel{ID: uuid.New(), Version: 9, Text: "Привет 🌍", Nullable: nil}
	query := &fakeQuery{}
	session := newFakeSession(t, query)
	ctx := context.Background()
	store := newReadModelStore(session, DefaultOptions(), "messages", contractID, nil)

	if err := store.UpsertAsync(ctx, model); err != nil {
		t.Fatalf("UpsertAsync: %v", err)
	}
	assertCQL(t, query.statement, `INSERT INTO "read_models"."projections" (model_type, id, data, version, updated_at) VALUES (?, ?, ?, NULL, toTimestamp(now()))`)
	if len(query.values) != 3 || query.values[0] != "messages" || query.values[1] != cqlUUID(model.ID) {
		t.Fatalf("bind values = %#v, want model type and id", query.values)
	}
	var decoded contractModel
	if err := json.Unmarshal([]byte(query.values[2].(string)), &decoded); err != nil {
		t.Fatalf("stored JSON: %v", err)
	}
	if !reflect.DeepEqual(decoded, model) {
		t.Errorf("stored model = %#v, want %#v", decoded, model)
	}
	if query.ctx != ctx {
		t.Error("upsert did not receive context")
	}
}

func TestDeleteUsesCompletePhysicalKey(t *testing.T) {
	sharedID := uuid.New()
	for _, modelType := range []string{"messages", "audit"} {
		query := &fakeQuery{}
		session := newFakeSession(t, query)
		store := newReadModelStore(session, DefaultOptions(), modelType, contractID, nil)
		if err := store.DeleteAsync(context.Background(), sharedID); err != nil {
			t.Fatalf("DeleteAsync(%s): %v", modelType, err)
		}
		assertCQL(t, query.statement, `DELETE FROM "read_models"."projections" WHERE model_type = ? AND id = ?`)
		if !reflect.DeepEqual(query.values, []any{modelType, cqlUUID(sharedID)}) {
			t.Errorf("delete %s values = %#v", modelType, query.values)
		}
	}
}

func TestStoreValidatesDependenciesAndMarshalingBeforeDatabaseAccess(t *testing.T) {
	ctx := context.Background()
	model := contractModel{ID: uuid.New()}
	withoutID := newReadModelStore[contractModel](newFakeSession(t), DefaultOptions(), "messages", nil, nil)
	if err := withoutID.UpsertAsync(ctx, model); err == nil {
		t.Error("UpsertAsync accepted a nil ID extractor")
	}
	withoutSession := newReadModelStore(nil, DefaultOptions(), "messages", contractID, nil)
	if err := withoutSession.UpsertAsync(ctx, model); err == nil {
		t.Error("UpsertAsync accepted a nil session")
	}
	if err := withoutSession.DeleteAsync(ctx, model.ID); err == nil {
		t.Error("DeleteAsync accepted a nil session")
	}

	unsupported := newReadModelStore(newFakeSession(t), DefaultOptions(), "messages", func(any) uuid.UUID { return uuid.Nil }, nil)
	if err := unsupported.UpsertAsync(ctx, make(chan int)); err == nil {
		t.Error("UpsertAsync accepted an unsupported JSON value")
	}

	invalidOptions := DefaultOptions()
	invalidOptions.TableName = `invalid"; DROP TABLE "projections`
	store := newReadModelStore(newFakeSession(t), invalidOptions, "messages", contractID, nil)
	if err := store.UpsertAsync(ctx, model); !errors.Is(err, ErrInvalidOptions) {
		t.Errorf("unsafe table error = %v", err)
	}
}

func TestStoreHonorsCanceledContextBeforeDatabaseAccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session := newFakeSession(t)
	store := newReadModelStore(session, DefaultOptions(), "messages", contractID, nil)
	model := contractModel{ID: uuid.New()}
	if err := store.UpsertAsync(ctx, model); !errors.Is(err, context.Canceled) {
		t.Errorf("UpsertAsync error = %v", err)
	}
	if err := store.DeleteAsync(ctx, model.ID); !errors.Is(err, context.Canceled) {
		t.Errorf("DeleteAsync error = %v", err)
	}
	if len(session.queries) != 0 {
		t.Fatal("canceled store operations reached the database")
	}
}

func TestStoreWrapsDriverErrors(t *testing.T) {
	driverErr := errors.New("write failed")
	query := &fakeQuery{execErr: driverErr}
	session := newFakeSession(t, query)
	store := newReadModelStore(session, DefaultOptions(), "messages", contractID, nil)
	if err := store.UpsertAsync(context.Background(), contractModel{}); !errors.Is(err, driverErr) {
		t.Errorf("UpsertAsync error = %v, want wrapped driver error", err)
	}
}

func TestVersionedInsertUsesLWTAndSerialConsistency(t *testing.T) {
	model := contractModel{ID: uuid.New(), Version: 3, Text: "v3"}
	insert := &fakeQuery{mapScanCAS: func(map[string]any) (bool, error) { return true, nil }}
	session := newFakeSession(t, insert)
	store := newVersionedReadModelStore(session, DefaultOptions(), "messages", contractID, contractVersion, nil)
	if err := store.UpsertAsync(context.Background(), model); err != nil {
		t.Fatalf("UpsertAsync: %v", err)
	}
	session.assertDrained()
	assertCQL(t, insert.statement, `INSERT INTO "read_models"."projections" (model_type, id, data, version, updated_at) VALUES (?, ?, ?, ?, toTimestamp(now())) IF NOT EXISTS`)
	if insert.serialConsistency != gocql.LocalSerial {
		t.Errorf("serial consistency = %v", insert.serialConsistency)
	}
	if len(insert.values) != 4 || insert.values[0] != "messages" || insert.values[1] != cqlUUID(model.ID) || insert.values[3] != int64(3) {
		t.Errorf("insert values = %#v", insert.values)
	}
}

func TestVersionedExistingRowUsesAtomicCompareAndSet(t *testing.T) {
	model := contractModel{ID: uuid.New(), Version: 4, Text: "v4"}
	insert := &fakeQuery{mapScanCAS: func(map[string]any) (bool, error) { return false, nil }}
	update := &fakeQuery{scanCAS: func(dest ...any) (bool, error) { return true, nil }}
	session := newFakeSession(t, insert, update)
	store := newVersionedReadModelStore(session, DefaultOptions(), "messages", contractID, contractVersion, nil)
	if err := store.UpsertAsync(context.Background(), model); err != nil {
		t.Fatalf("UpsertAsync: %v", err)
	}
	session.assertDrained()
	assertCQL(t, update.statement, `UPDATE "read_models"."projections" SET data = ?, version = ?, updated_at = toTimestamp(now()) WHERE model_type = ? AND id = ? IF version < ?`)
	if update.serialConsistency != gocql.LocalSerial {
		t.Errorf("serial consistency = %v", update.serialConsistency)
	}
	if len(update.values) != 5 || update.values[1] != int64(4) || update.values[2] != "messages" || update.values[3] != cqlUUID(model.ID) || update.values[4] != int64(4) {
		t.Errorf("update values = %#v", update.values)
	}
}

func TestVersionedStaleReplayAndSameVersionRaceReturnConflict(t *testing.T) {
	for _, version := range []int64{2, 3} {
		insert := &fakeQuery{mapScanCAS: func(map[string]any) (bool, error) { return false, nil }}
		update := &fakeQuery{scanCAS: func(dest ...any) (bool, error) {
			current := int64(3)
			*(dest[0].(**int64)) = &current
			return false, nil
		}}
		session := newFakeSession(t, insert, update)
		store := newVersionedReadModelStore(session, DefaultOptions(), "messages", contractID, contractVersion, nil)
		err := store.UpsertAsync(context.Background(), contractModel{ID: uuid.New(), Version: version})
		if !errors.Is(err, ErrVersionConflict) {
			t.Errorf("version %d error = %v, want ErrVersionConflict", version, err)
		}
	}
}

func TestVersionedStoreValidatesVersionExtractorAndStopsOnInsertError(t *testing.T) {
	withoutVersion := newVersionedReadModelStore(newFakeSession(t), DefaultOptions(), "messages", contractID, nil, nil)
	if err := withoutVersion.UpsertAsync(context.Background(), contractModel{}); err == nil {
		t.Fatal("versioned store accepted a nil version extractor")
	}

	driverErr := errors.New("Paxos failed")
	insert := &fakeQuery{mapScanCAS: func(map[string]any) (bool, error) { return false, driverErr }}
	session := newFakeSession(t, insert)
	store := newVersionedReadModelStore(session, DefaultOptions(), "messages", contractID, contractVersion, nil)
	if err := store.UpsertAsync(context.Background(), contractModel{}); !errors.Is(err, driverErr) {
		t.Errorf("insert error = %v", err)
	}
	session.assertDrained()
}

func TestVersionedDeleteIsExplicitlyUnsupportedWithoutVersionedTombstone(t *testing.T) {
	session := newFakeSession(t)
	store := newVersionedReadModelStore(session, DefaultOptions(), "messages", contractID, contractVersion, nil)
	if err := store.DeleteAsync(context.Background(), uuid.New()); !errors.Is(err, ErrDeleteUnsupported) {
		t.Fatalf("DeleteAsync error = %v, want ErrDeleteUnsupported", err)
	}
	if len(session.queries) != 0 {
		t.Fatal("versioned delete issued a physical delete without a tombstone")
	}
}
