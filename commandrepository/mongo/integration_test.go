//go:build integration

package mongo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestIntegrationFullEventSourcingStoresThreeEventsAndReadsOrderedQueries(t *testing.T) {
	db, opts := newIntegrationMongoDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := EnsureIndexes(ctx, db, opts, testLogger()); err != nil {
		t.Fatalf("EnsureIndexes: %v (DTF_TEST_MONGO must identify a usable replica set)", err)
	}
	if err := EnsureIndexes(ctx, db, opts, testLogger()); err != nil {
		t.Fatalf("second EnsureIndexes must be idempotent: %v", err)
	}

	repo := NewFullEventSourcingRepository(db, opts, testLogger())
	aggregateID := uuid.New()
	correlation := uuid.New()
	events := []*DomainEventDocument{
		integrationMongoEvent(aggregateID, 1, correlation),
		integrationMongoEvent(aggregateID, 2, correlation),
		integrationMongoEvent(aggregateID, 3, correlation),
	}
	for _, event := range events {
		if err := repo.SaveEvent(ctx, event); err != nil {
			t.Fatalf("SaveEvent version %d: %v", event.Version, err)
		}
	}
	if events[0].ObjectID.IsZero() || events[1].ObjectID.IsZero() || events[2].ObjectID.IsZero() || events[0].ObjectID == events[1].ObjectID || events[1].ObjectID == events[2].ObjectID {
		t.Fatalf("event ObjectIDs are not independent and non-zero: %s, %s, %s", events[0].ObjectID.Hex(), events[1].ObjectID.Hex(), events[2].ObjectID.Hex())
	}

	stored, readErr := repo.GetByID(ctx, aggregateID)
	assertMongoEventVersions(t, mustMongoEvents(t, stored, readErr), 1, 2, 3)
	history, readErr := repo.GetByIDThroughVersion(ctx, aggregateID, 2)
	assertMongoEventVersions(t, mustMongoEvents(t, history, readErr), 1, 2)
	latest, err := repo.GetLatestByID(ctx, aggregateID)
	if err != nil || latest.Version != 3 {
		t.Fatalf("GetLatestByID = %#v, %v; want version 3", latest, err)
	}
	exact, err := repo.GetByIDAndVersion(ctx, aggregateID, 2)
	if err != nil || exact.Version != 2 || exact.ID != aggregateID {
		t.Fatalf("GetByIDAndVersion = %#v, %v", exact, err)
	}
	correlated, readErr := repo.GetAllByCorrelationToken(ctx, correlation)
	assertMongoEventVersions(t, mustMongoEvents(t, correlated, readErr), 1, 2, 3)
	first, err := repo.GetByCorrelationToken(ctx, correlation)
	if err != nil || first.Version != 1 {
		t.Fatalf("GetByCorrelationToken = %#v, %v; want deterministic first version", first, err)
	}
	if count, err := repo.GetEventCount(ctx, aggregateID); err != nil || count != 3 {
		t.Fatalf("GetEventCount = %d, %v; want 3", count, err)
	}

	if _, err := repo.GetByIDAndVersion(ctx, aggregateID, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing exact event error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetLatestByID(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing latest event error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetByCorrelationToken(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing correlation error = %v, want ErrNotFound", err)
	}
	duplicate := integrationMongoEvent(aggregateID, 3, uuid.New())
	if err := repo.SaveEvent(ctx, duplicate); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate (aggregate_id, version) error = %v, want ErrConflict", err)
	}

	var raw bson.Raw
	if err := db.Collection(opts.EventsCollection).FindOne(ctx, eventByIDAndVersionFilter(aggregateID, 2)).Decode(&raw); err != nil {
		t.Fatalf("read raw stored event: %v", err)
	}
	assertUUIDBinaryFields(t, raw)
	if raw.Lookup("_id").ObjectID() != events[1].ObjectID {
		t.Errorf("stored _id = %s, want independent event ObjectID %s", raw.Lookup("_id").ObjectID().Hex(), events[1].ObjectID.Hex())
	}
}

func TestIntegrationSnapshotAfterNStoresSnapshotsAndReplaysOnlyTail(t *testing.T) {
	db, opts := newIntegrationMongoDatabase(t)
	opts.Strategy = commandrepository.SnapshotAfterN
	opts.SnapshotInterval = 2
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := EnsureIndexes(ctx, db, opts, testLogger()); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	repo := NewSnapshotRepository(db, opts, testLogger())
	aggregateID := uuid.New()

	if err := repo.SaveEventExpected(ctx, integrationMongoEvent(aggregateID, 1, uuid.New()), 0); err != nil {
		t.Fatalf("first non-snapshot append: %v", err)
	}
	second := integrationMongoEvent(aggregateID, 2, uuid.New())
	if err := repo.SaveEventExpected(ctx, second, 1); !errors.Is(err, ErrSnapshotStateRequired) {
		t.Fatalf("Nth append without full state error = %v, want ErrSnapshotStateRequired", err)
	}
	if count, err := repo.GetEventCount(ctx, aggregateID); err != nil || count != 1 {
		t.Fatalf("failed Nth append was not rolled back: count=%d err=%v, want 1", count, err)
	}
	if err := repo.SaveEventWithStateExpected(ctx, second, 1, `{"count":2}`); err != nil {
		t.Fatalf("append with automatic snapshot: %v", err)
	}
	if err := repo.SaveEventWithStateExpected(ctx, integrationMongoEvent(aggregateID, 3, uuid.New()), 2, ""); err != nil {
		t.Fatalf("post-snapshot tail append: %v", err)
	}

	replay, err := repo.GetLatestSnapshotReplay(ctx, aggregateID)
	if err != nil {
		t.Fatalf("GetLatestSnapshotReplay: %v", err)
	}
	if replay.Snapshot == nil || replay.Snapshot.Version != 2 || replay.Snapshot.AggregateJSON != `{"count":2}` {
		t.Fatalf("latest replay snapshot = %#v, want version 2 full state", replay.Snapshot)
	}
	assertMongoEventVersions(t, replay.Tail, 3)
	throughTwo, err := repo.GetSnapshotReplayThroughVersion(ctx, aggregateID, 2)
	if err != nil || throughTwo.Snapshot == nil || throughTwo.Snapshot.Version != 2 || len(throughTwo.Tail) != 0 {
		t.Fatalf("replay through version 2 = %#v, %v", throughTwo, err)
	}

	fourth := integrationMongoEvent(aggregateID, 4, uuid.New())
	if err := repo.SaveEventWithStateExpected(ctx, fourth, 3, `{"count":4}`); err != nil {
		t.Fatalf("second automatic snapshot append: %v", err)
	}
	if err := repo.SaveSnapshot(ctx, aggregateID, 4, `{"count":4}`); err != nil {
		t.Fatalf("idempotent same snapshot save: %v", err)
	}
	if err := repo.SaveSnapshot(ctx, aggregateID, 4, `{"count":999}`); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting snapshot replacement error = %v, want ErrConflict", err)
	}
	latest, err := repo.GetLatestSnapshotReplay(ctx, aggregateID)
	if err != nil || latest.Snapshot == nil || latest.Snapshot.Version != 4 || len(latest.Tail) != 0 {
		t.Fatalf("latest replay after second snapshot = %#v, %v", latest, err)
	}
	if count, err := repo.GetEventCount(ctx, aggregateID); err != nil || count != 4 {
		t.Fatalf("snapshot strategy event count = %d, %v; want 4", count, err)
	}
	if count, err := db.Collection(opts.SnapshotsCollection).CountDocuments(ctx, bson.M{}); err != nil || count != 2 {
		t.Fatalf("stored snapshot count = %d, %v; want 2", count, err)
	}
	if _, err := repo.GetSnapshot(ctx, aggregateID, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing exact snapshot error = %v, want ErrNotFound", err)
	}
}

func TestIntegrationSaveEventExpectedConcurrencyHasOneWinner(t *testing.T) {
	db, opts := newIntegrationMongoDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := EnsureIndexes(ctx, db, opts, testLogger()); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	repo := NewFullEventSourcingRepository(db, opts, testLogger())
	aggregateID := uuid.New()
	if err := repo.SaveEventExpected(ctx, integrationMongoEvent(aggregateID, 1, uuid.New()), 0); err != nil {
		t.Fatalf("initial expected-version append: %v", err)
	}
	contenders := []*DomainEventDocument{
		integrationMongoEvent(aggregateID, 2, uuid.New()),
		integrationMongoEvent(aggregateID, 3, uuid.New()),
	}
	start := make(chan struct{})
	type appendResult struct {
		index int
		err   error
	}
	results := make(chan appendResult, len(contenders))
	for i, contender := range contenders {
		go func(index int, event *DomainEventDocument) {
			<-start
			results <- appendResult{index: index, err: repo.SaveEventExpected(ctx, event, 1)}
		}(i, contender)
	}
	close(start)
	successIndex, conflictCount := -1, 0
	for range contenders {
		result := <-results
		if result.err == nil {
			if successIndex != -1 {
				t.Fatal("both concurrent expected-version appends succeeded")
			}
			successIndex = result.index
		} else if errors.Is(result.err, ErrVersionConflict) {
			conflictCount++
		} else {
			t.Fatalf("concurrent append error = %v, want success or ErrVersionConflict", result.err)
		}
	}
	if successIndex == -1 || conflictCount != 1 {
		t.Fatalf("concurrent appends successIndex=%d conflicts=%d, want one success and one conflict", successIndex, conflictCount)
	}
	winnerVersion := contenders[successIndex].Version
	afterRace, readErr := repo.GetByID(ctx, aggregateID)
	assertMongoEventVersions(t, mustMongoEvents(t, afterRace, readErr), 1, winnerVersion)
}

func TestIntegrationStateOnlyConcurrencyHasOneWinner(t *testing.T) {
	db, opts := newIntegrationMongoDatabase(t)
	opts.Strategy = commandrepository.StateOnly
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := EnsureIndexes(ctx, db, opts, testLogger()); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	repo := NewStateOnlyRepository(db, opts, testLogger())
	aggregateID := uuid.New()
	if err := repo.SaveState(ctx, &AggregateStateDocument{ID: aggregateID, Version: 1, AggregateJSON: `{"count":1}`}, 0); err != nil {
		t.Fatalf("initial SaveState: %v", err)
	}
	contenders := []*AggregateStateDocument{
		{ID: aggregateID, Version: 2, AggregateJSON: `{"count":2}`},
		{ID: aggregateID, Version: 3, AggregateJSON: `{"count":3}`},
	}
	start := make(chan struct{})
	results := make(chan error, len(contenders))
	var wg sync.WaitGroup
	for _, contender := range contenders {
		wg.Add(1)
		go func(state *AggregateStateDocument) {
			defer wg.Done()
			<-start
			results <- repo.SaveState(ctx, state, 1)
		}(contender)
	}
	close(start)
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrVersionConflict):
			conflicts++
		default:
			t.Fatalf("concurrent SaveState error = %v, want success or ErrVersionConflict", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent SaveState successes=%d conflicts=%d, want one each", successes, conflicts)
	}
	current, err := repo.LoadState(ctx, aggregateID)
	if err != nil || (current.Version != 2 && current.Version != 3) {
		t.Fatalf("LoadState after race = %#v, %v", current, err)
	}
	if _, err := repo.LoadState(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing LoadState error = %v, want ErrNotFound", err)
	}
}

func newIntegrationMongoDatabase(t *testing.T) (*mongodriver.Database, Options) {
	t.Helper()
	uri := strings.TrimSpace(os.Getenv("DTF_TEST_MONGO"))
	if uri == "" {
		t.Fatal("DTF_TEST_MONGO is required for integration tests; use a real MongoDB replica-set connection string (no localhost fallback or skip)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := mongodriver.Connect(ctx, options.Client().ApplyURI(uri).SetConnectTimeout(10*time.Second).SetServerSelectionTimeout(10*time.Second))
	if err != nil {
		t.Fatalf("connect DTF_TEST_MONGO: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		t.Fatalf("ping DTF_TEST_MONGO: %v; integration tests must fail when real MongoDB is unavailable", err)
	}
	opts := DefaultOptions()
	opts.DatabaseName = fmt.Sprintf("dtf_go_mongo_integration_%s", strings.ReplaceAll(uuid.NewString(), "-", ""))
	db := client.Database(opts.DatabaseName)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		if err := db.Drop(cleanupCtx); err != nil {
			t.Errorf("drop integration database: %v", err)
		}
		if err := client.Disconnect(cleanupCtx); err != nil {
			t.Errorf("disconnect integration Mongo client: %v", err)
		}
	})
	return db, opts
}

func integrationMongoEvent(id uuid.UUID, version int64, correlation uuid.UUID) *DomainEventDocument {
	return &DomainEventDocument{
		ID:                      id,
		Version:                 version,
		CorrelationToken:        correlation,
		BoundedContext:          "Integration",
		CommandName:             fmt.Sprintf("Command%d", version),
		SubjectName:             "Aggregate",
		ChangedValueObjectsJSON: fmt.Sprintf(`{"version":%d}`, version),
		Result:                  "ok",
	}
}

func mustMongoEvents(t *testing.T, docs []DomainEventDocument, err error) []DomainEventDocument {
	t.Helper()
	if err != nil {
		t.Fatalf("read events: %v", err)
	}
	return docs
}

func assertMongoEventVersions(t *testing.T, docs []DomainEventDocument, want ...int64) {
	t.Helper()
	if len(docs) != len(want) {
		t.Fatalf("event count = %d, want %d; docs=%#v", len(docs), len(want), docs)
	}
	for i := range want {
		if docs[i].Version != want[i] {
			t.Errorf("event[%d] version = %d, want %d", i, docs[i].Version, want[i])
		}
	}
}
