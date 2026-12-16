package mongo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
)

func TestOptionsDefaultsAndValidation(t *testing.T) {
	if got, want := (Options{}).withDefaults(), DefaultOptions(); !reflect.DeepEqual(got, want) {
		t.Errorf("zero Options defaults = %#v, want %#v", got, want)
	}
	custom := Options{
		ConnectionString:    "mongodb://example:27017/?replicaSet=rs0",
		DatabaseName:        "custom",
		Strategy:            commandrepository.SnapshotAfterN,
		SnapshotInterval:    25,
		EventsCollection:    "events_custom",
		SnapshotsCollection: "snapshots_custom",
		StatesCollection:    "states_custom",
	}
	if got := custom.withDefaults(); !reflect.DeepEqual(got, custom) {
		t.Errorf("explicit options were changed: got %#v, want %#v", got, custom)
	}
	if err := custom.withDefaults().validate(); err != nil {
		t.Fatalf("valid options: %v", err)
	}
	for name, opts := range map[string]Options{
		"unknown strategy":      {Strategy: commandrepository.EventStoreStrategy(99)},
		"negative interval":     {Strategy: commandrepository.SnapshotAfterN, SnapshotInterval: -1},
		"blank database":        {DatabaseName: " "},
		"blank collection name": {EventsCollection: " "},
	} {
		t.Run(name, func(t *testing.T) {
			if err := opts.withDefaults().validate(); !errors.Is(err, ErrInvalidOptions) {
				t.Fatalf("validate error = %v, want ErrInvalidOptions", err)
			}
		})
	}
}

func TestIndexDefinitionsUseAggregateVersionIdentity(t *testing.T) {
	models := eventIndexModels()
	if len(models) == 0 {
		t.Fatal("no event indexes")
	}
	assertUniqueAggregateVersionIndex(t, models[0])
	for _, model := range []mongodriver.IndexModel{snapshotIndexModel(), stateIndexModel(), streamHeadIndexModel()} {
		raw, err := bson.Marshal(model.Keys)
		if err != nil {
			t.Fatalf("marshal index keys: %v", err)
		}
		if bson.Raw(raw).Lookup("aggregate_id").Type != bson.TypeInt32 || bson.Raw(raw).Lookup("aggregate_id").Int32() != 1 {
			t.Errorf("index keys = %v, want ascending aggregate_id", model.Keys)
		}
		if bson.Raw(raw).Lookup("_id").Type != 0 {
			t.Errorf("index still contains aggregate _id: %v", model.Keys)
		}
		if model.Options == nil || model.Options.Unique == nil || !*model.Options.Unique {
			t.Errorf("index is not unique: %#v", model.Options)
		}
	}
	if raw, _ := bson.Marshal(snapshotIndexModel().Keys); bson.Raw(raw).Lookup("version").Int32() != 1 {
		t.Errorf("snapshot unique index lacks version: %v", snapshotIndexModel().Keys)
	}
}

func assertUniqueAggregateVersionIndex(t *testing.T, model mongodriver.IndexModel) {
	t.Helper()
	raw, err := bson.Marshal(model.Keys)
	if err != nil {
		t.Fatalf("marshal event index keys: %v", err)
	}
	if bson.Raw(raw).Lookup("aggregate_id").Int32() != 1 || bson.Raw(raw).Lookup("version").Int32() != 1 || bson.Raw(raw).Lookup("_id").Type != 0 {
		t.Errorf("event unique index keys = %v, want (aggregate_id, version), not _id", model.Keys)
	}
	if model.Options == nil || model.Options.Unique == nil || !*model.Options.Unique {
		t.Errorf("event aggregate/version index is not unique: %#v", model.Options)
	}
}

func TestEventQueriesFilterByAggregateUUIDAndInt64Version(t *testing.T) {
	id := uuid.MustParse(fixtureAggregateID)
	raw, err := bson.Marshal(eventByIDFilter(id))
	if err != nil {
		t.Fatalf("marshal ID filter: %v", err)
	}
	assertFilterUUID(t, raw, "aggregate_id", id)
	if bson.Raw(raw).Lookup("_id").Type != 0 {
		t.Fatalf("ID filter still targets _id: %v", raw)
	}

	raw, err = bson.Marshal(eventByIDAndVersionFilter(id, int64(9223372036854775806)))
	if err != nil {
		t.Fatalf("marshal exact filter: %v", err)
	}
	assertFilterUUID(t, raw, "aggregate_id", id)
	if got := bson.Raw(raw).Lookup("version").Int64(); got != int64(9223372036854775806) {
		t.Errorf("version = %d, want exact int64", got)
	}

	after, through := int64(2), int64(5)
	raw, err = bson.Marshal(eventHistoryFilter(id, &after, &through))
	if err != nil {
		t.Fatalf("marshal history filter: %v", err)
	}
	version := bson.Raw(raw).Lookup("version").Document()
	if version.Lookup("$gt").Int64() != 2 || version.Lookup("$lte").Int64() != 5 {
		t.Errorf("history predicate = %v, want version > 2 and <= 5", version)
	}

	correlation := uuid.MustParse(fixtureCorrelation)
	raw, err = bson.Marshal(eventsByCorrelationFilter(correlation))
	if err != nil {
		t.Fatalf("marshal correlation filter: %v", err)
	}
	assertFilterUUID(t, raw, "correlation_token", correlation)
}

func assertFilterUUID(t *testing.T, raw bson.Raw, field string, want uuid.UUID) {
	t.Helper()
	subtype, data := bson.Raw(raw).Lookup(field).Binary()
	if subtype != bson.TypeBinaryUUID || len(data) != 16 || !reflect.DeepEqual(data, want[:]) {
		t.Errorf("%s = subtype %d, %x; want standard UUID %s", field, subtype, data, want)
	}
}

func TestMongoErrorsAreTypedAndRetainCancellation(t *testing.T) {
	id := uuid.MustParse(fixtureAggregateID)
	err := mapMongoError("event", id, 7, mongodriver.ErrNoDocuments)
	var notFound *NotFoundError
	if !errors.Is(err, ErrNotFound) || !errors.As(err, &notFound) || notFound.AggregateID != id || notFound.Version != 7 {
		t.Fatalf("no documents mapped to %T %#v (%v), want typed not found", err, notFound, err)
	}

	err = mapMongoError("event", id, 7, mongodriver.CommandError{Code: 11000, Message: "duplicate key"})
	var conflict *ConflictError
	if !errors.Is(err, ErrConflict) || !errors.As(err, &conflict) || conflict.AggregateID != id || conflict.Version != 7 {
		t.Fatalf("duplicate key mapped to %T %#v (%v), want typed conflict", err, conflict, err)
	}

	versionConflict := &VersionConflictError{AggregateID: id, ExpectedVersion: 6, ActualVersion: 7}
	if !errors.Is(versionConflict, ErrVersionConflict) || !errors.Is(versionConflict, ErrConflict) {
		t.Fatalf("version conflict does not match its sentinels: %v", versionConflict)
	}

	err = mapMongoError("event", id, 7, fmt.Errorf("driver: %w", context.Canceled))
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) {
		t.Fatalf("cancellation mapping lost identity: %v", err)
	}
}

func TestCollectEventsPropagatesDecodeIterationCloseAndCancellation(t *testing.T) {
	first := fixtureEventDocument(t)
	second := first
	second.Version = 2
	t.Run("ordered documents", func(t *testing.T) {
		cursor := &fakeEventCursor{docs: []DomainEventDocument{first, second}}
		docs, err := collectEvents(context.Background(), cursor)
		if err != nil || len(docs) != 2 || docs[0].Version != first.Version || docs[1].Version != 2 {
			t.Fatalf("collectEvents = %#v, %v", docs, err)
		}
		if !cursor.closed {
			t.Fatal("cursor was not closed")
		}
	})
	for _, tc := range []struct {
		name string
		cur  *fakeEventCursor
		want error
	}{
		{name: "decode", cur: &fakeEventCursor{docs: []DomainEventDocument{first}, decodeErr: errFakeDecode}, want: errFakeDecode},
		{name: "iteration", cur: &fakeEventCursor{docs: []DomainEventDocument{first}, iterationErr: errFakeIteration}, want: errFakeIteration},
		{name: "close", cur: &fakeEventCursor{closeErr: errFakeClose}, want: errFakeClose},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := collectEvents(context.Background(), tc.cur); !errors.Is(err, tc.want) {
				t.Fatalf("collectEvents error = %v, want %v", err, tc.want)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cursor := &fakeEventCursor{}
	if _, err := collectEvents(ctx, cursor); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled collectEvents error = %v", err)
	}
	if cursor.nextCalls != 0 {
		t.Fatalf("Next called %d times after cancellation", cursor.nextCalls)
	}
}

func TestStrategiesRejectDishonestOperationsBeforeDatabaseAccess(t *testing.T) {
	logger := testLogger()
	full := NewFullEventSourcingRepository(nil, DefaultOptions(), logger)
	if err := full.SaveSnapshot(context.Background(), uuid.New(), 1, `{}`); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("FullES SaveSnapshot error = %v, want ErrUnsupported", err)
	}
	if err := full.SaveEvent(context.Background(), nil); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("FullES nil SaveEvent error = %v, want ErrInvalidDocument", err)
	}

	state := NewStateOnlyRepository(nil, DefaultOptions(), logger)
	if _, err := state.GetByID(context.Background(), uuid.New()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("StateOnly GetByID error = %v, want ErrUnsupported", err)
	}
	if err := state.SaveEvent(context.Background(), &DomainEventDocument{}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("StateOnly SaveEvent error = %v, want ErrUnsupported", err)
	}
	if err := state.SaveSnapshot(context.Background(), uuid.New(), 1, `{}`); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("StateOnly SaveSnapshot error = %v, want ErrUnsupported", err)
	}
	if err := state.SaveState(context.Background(), &AggregateStateDocument{ID: uuid.New(), Version: 1, AggregateJSON: `[]`}, 0); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("StateOnly array SaveState error = %v, want ErrInvalidState", err)
	}

	doc := &DomainEventDocument{ID: uuid.New(), Version: 20}
	if snapshotRequired(1, 2) || !snapshotRequired(2, 2) {
		t.Fatal("snapshot policy does not use the stored-event ordinal")
	}
	if err := validateSnapshotState(doc, 1, 2, ""); err != nil {
		t.Fatalf("non-Nth append unexpectedly requires state: %v", err)
	}
	if err := validateSnapshotState(doc, 2, 2, " \n"); !errors.Is(err, ErrSnapshotStateRequired) {
		t.Fatalf("Nth ordinal without state error = %v, want ErrSnapshotStateRequired", err)
	}
	if err := validateSnapshotState(doc, 2, 2, `[]`); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("Nth ordinal with non-object state error = %v, want ErrInvalidState", err)
	}
	if err := validateSnapshotState(doc, 2, 2, `{"count":20}`); err != nil {
		t.Fatalf("Nth ordinal with complete state: %v", err)
	}
	// Version 20 is divisible by 2, but ordinal 3 is not an Nth stored event.
	if err := validateSnapshotState(doc, 3, 2, ""); err != nil {
		t.Fatalf("snapshot policy confused event version with stream ordinal: %v", err)
	}
}

func TestRepositoryChecksCancellationBeforeNilDatabase(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo := NewFullEventSourcingRepository(nil, DefaultOptions(), testLogger())
	if _, err := repo.GetByID(ctx, uuid.New()); !errors.Is(err, context.Canceled) {
		t.Fatalf("GetByID cancellation error = %v", err)
	}
	doc := &DomainEventDocument{ID: uuid.New(), Version: 1}
	if err := repo.SaveEvent(ctx, doc); !errors.Is(err, context.Canceled) {
		t.Fatalf("SaveEvent cancellation error = %v", err)
	}
}

func TestNewRepositorySelectsRequestedStrategy(t *testing.T) {
	for _, tc := range []struct {
		strategy commandrepository.EventStoreStrategy
		want     any
	}{
		{commandrepository.FullEventSourcing, (*FullEventSourcingRepository)(nil)},
		{commandrepository.SnapshotAfterN, (*SnapshotRepository)(nil)},
		{commandrepository.StateOnly, (*StateOnlyRepository)(nil)},
	} {
		opts := DefaultOptions()
		opts.Strategy = tc.strategy
		repo, err := NewRepository(nil, opts, testLogger())
		if err != nil || reflect.TypeOf(repo) != reflect.TypeOf(tc.want) {
			t.Errorf("NewRepository(%v) = %T, %v; want %T", tc.strategy, repo, err, tc.want)
		}
	}
	opts := DefaultOptions()
	opts.Strategy = commandrepository.EventStoreStrategy(99)
	if _, err := NewRepository(nil, opts, testLogger()); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("unknown strategy error = %v, want ErrInvalidOptions", err)
	}
}

func TestFullEventSourcingSaveEventRejectsInvalidDocumentBeforeNilDatabase(t *testing.T) {
	repo := NewFullEventSourcingRepository(nil, DefaultOptions(), testLogger())
	for _, doc := range []*DomainEventDocument{
		{Version: 1},
		{ID: uuid.New(), Version: 0},
		{ID: uuid.New(), Version: -1},
	} {
		if err := repo.SaveEvent(context.Background(), doc); !errors.Is(err, ErrInvalidDocument) {
			t.Errorf("SaveEvent(%#v) error = %v, want ErrInvalidDocument", doc, err)
		}
	}
	valid := &DomainEventDocument{ID: uuid.New(), Version: 1}
	if err := repo.SaveEvent(context.Background(), valid); err == nil || !strings.Contains(err.Error(), "database is nil") {
		t.Errorf("valid SaveEvent with nil database error = %v, want explicit nil database error", err)
	}
}

var (
	errFakeDecode    = errors.New("fake decode failure")
	errFakeIteration = errors.New("fake iteration failure")
	errFakeClose     = errors.New("fake close failure")
)

type fakeEventCursor struct {
	docs         []DomainEventDocument
	index        int
	nextCalls    int
	decodeErr    error
	iterationErr error
	closeErr     error
	closed       bool
}

func (c *fakeEventCursor) Next(context.Context) bool {
	c.nextCalls++
	if c.index >= len(c.docs) {
		return false
	}
	c.index++
	return true
}

func (c *fakeEventCursor) Decode(target any) error {
	if c.decodeErr != nil {
		return c.decodeErr
	}
	doc, ok := target.(*DomainEventDocument)
	if !ok {
		return fmt.Errorf("unexpected decode target %T", target)
	}
	*doc = c.docs[c.index-1]
	return nil
}

func (c *fakeEventCursor) Err() error { return c.iterationErr }
func (c *fakeEventCursor) Close(context.Context) error {
	c.closed = true
	return c.closeErr
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Compile-time interface checks keep the additive strategy APIs honest.
var (
	_ EventStoreRepository = (*FullEventSourcingRepository)(nil)
	_ EventStoreRepository = (*SnapshotRepository)(nil)
	_ EventStoreRepository = (*StateOnlyRepository)(nil)
	_ StateStore           = (*StateOnlyRepository)(nil)
)
