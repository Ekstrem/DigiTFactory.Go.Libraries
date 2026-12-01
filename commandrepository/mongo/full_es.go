package mongo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// FullEventSourcingRepository stores every event in aggregate/version order.
type FullEventSourcingRepository struct {
	db     *mongodriver.Database
	opts   Options
	logger *slog.Logger
}

// NewFullEventSourcingRepository creates a FullES repository. A nil logger is
// safe; collection defaults are applied without changing the caller's Options.
func NewFullEventSourcingRepository(db *mongodriver.Database, opts Options, logger *slog.Logger) *FullEventSourcingRepository {
	return &FullEventSourcingRepository{db: db, opts: opts.withDefaults(), logger: repositoryLogger(logger)}
}

func (r *FullEventSourcingRepository) eventsCollection(ctx context.Context) (*mongodriver.Collection, error) {
	if r == nil {
		return nil, errors.New("FullES repository is nil")
	}
	if err := checkRepositoryContext(ctx, r.db, r.opts); err != nil {
		return nil, err
	}
	return r.db.Collection(r.opts.EventsCollection), nil
}

// GetByID returns the complete stream in ascending version/ObjectID order.
// An unknown aggregate has an empty stream; exact/latest lookups return ErrNotFound.
func (r *FullEventSourcingRepository) GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventDocument, error) {
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return nil, fmt.Errorf("get events by aggregate ID: %w", err)
	}
	return r.findEvents(ctx, coll, eventByIDFilter(id), eventVersionSort())
}

// GetByIDThroughVersion returns the complete history through an inclusive version.
func (r *FullEventSourcingRepository) GetByIDThroughVersion(ctx context.Context, id uuid.UUID, version int64) ([]DomainEventDocument, error) {
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return nil, fmt.Errorf("get event history through version: %w", err)
	}
	return r.findEvents(ctx, coll, eventHistoryFilter(id, nil, &version), eventVersionSort())
}

// GetLatestByID returns the event with the greatest resulting version.
func (r *FullEventSourcingRepository) GetLatestByID(ctx context.Context, id uuid.UUID) (*DomainEventDocument, error) {
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return nil, fmt.Errorf("get latest event: %w", err)
	}
	var doc DomainEventDocument
	if err := coll.FindOne(ctx, eventByIDFilter(id), options.FindOne().SetSort(latestEventSort())).Decode(&doc); err != nil {
		return nil, mapMongoError("event", id, 0, err)
	}
	return &doc, nil
}

// GetByIDAndVersion returns one exact historical event or a typed not-found error.
func (r *FullEventSourcingRepository) GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (*DomainEventDocument, error) {
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return nil, fmt.Errorf("get event by aggregate ID and version: %w", err)
	}
	var doc DomainEventDocument
	if err := coll.FindOne(ctx, eventByIDAndVersionFilter(id, version)).Decode(&doc); err != nil {
		return nil, mapMongoError("event", id, version, err)
	}
	return &doc, nil
}

// GetByCorrelationToken returns the deterministic first matching event in
// created-at/version/ObjectID order. Use GetAllByCorrelationToken for all matches.
func (r *FullEventSourcingRepository) GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventDocument, error) {
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return nil, fmt.Errorf("get event by correlation token: %w", err)
	}
	var doc DomainEventDocument
	err = coll.FindOne(ctx, eventsByCorrelationFilter(correlationToken), options.FindOne().SetSort(correlationEventSort())).Decode(&doc)
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return nil, &NotFoundError{Resource: "event", CorrelationToken: correlationToken}
	}
	if err != nil {
		return nil, fmt.Errorf("get event by correlation token %s: %w", correlationToken, err)
	}
	return &doc, nil
}

// GetAllByCorrelationToken returns every match in deterministic order. The
// correlation index is intentionally non-unique because several events may
// belong to one correlated command flow.
func (r *FullEventSourcingRepository) GetAllByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) ([]DomainEventDocument, error) {
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return nil, fmt.Errorf("get events by correlation token: %w", err)
	}
	return r.findEvents(ctx, coll, eventsByCorrelationFilter(correlationToken), correlationEventSort())
}

func (r *FullEventSourcingRepository) findEvents(ctx context.Context, coll *mongodriver.Collection, filter any, sort bson.D) ([]DomainEventDocument, error) {
	cursor, err := coll.Find(ctx, filter, options.Find().SetSort(sort))
	if err != nil {
		return nil, fmt.Errorf("find events: %w", err)
	}
	docs, err := collectEvents(ctx, cursor)
	if err != nil {
		return nil, err
	}
	return docs, nil
}

// SaveEvent appends an immutable event. The unique (aggregate_id, version)
// index detects duplicate versions even though every document has its own _id.
func (r *FullEventSourcingRepository) SaveEvent(ctx context.Context, doc *DomainEventDocument) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save event: %w", err)
	}
	if err := prepareEventForSave(doc); err != nil {
		return err
	}
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return fmt.Errorf("save event: %w", err)
	}
	if _, err := coll.InsertOne(ctx, doc); err != nil {
		return mapMongoError("event", doc.ID, doc.Version, err)
	}
	r.logger.Info("FullES: event saved", "aggregateId", doc.ID, "version", doc.Version, "documentId", doc.ObjectID)
	return nil
}

// SaveEventExpected atomically verifies the latest version and appends in a
// MongoDB transaction. A real replica set/sharded cluster is required.
func (r *FullEventSourcingRepository) SaveEventExpected(ctx context.Context, doc *DomainEventDocument, expectedVersion int64) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save event with expected version: %w", err)
	}
	if err := prepareEventForSave(doc); err != nil {
		return err
	}
	if expectedVersion < 0 || doc.Version <= expectedVersion {
		return &InvalidDocumentError{Document: "domain event", Field: "expected_version", Reason: fmt.Sprintf("expected version %d must be non-negative and less than new version %d", expectedVersion, doc.Version)}
	}
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return fmt.Errorf("save event with expected version: %w", err)
	}
	err = withMongoTransaction(ctx, r.db, func(sessionContext mongodriver.SessionContext) error {
		if err := advanceEventStream(sessionContext, r.db, r.opts, coll, doc, expectedVersion); err != nil {
			return err
		}
		_, err := coll.InsertOne(sessionContext, doc)
		return err
	})
	if err != nil {
		return expectedVersionError("event", doc, expectedVersion, err)
	}
	r.logger.Info("FullES: expected-version event saved", "aggregateId", doc.ID, "version", doc.Version, "expectedVersion", expectedVersion)
	return nil
}

func currentEventVersion(ctx context.Context, coll *mongodriver.Collection, id uuid.UUID) (int64, error) {
	var current struct {
		Version int64 `bson:"version"`
	}
	err := coll.FindOne(ctx, eventByIDFilter(id), options.FindOne().SetSort(latestEventSort()).SetProjection(bson.D{{Key: versionField, Value: 1}})).Decode(&current)
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read current event version: %w", err)
	}
	return current.Version, nil
}

func expectedVersionError(resource string, doc *DomainEventDocument, expectedVersion int64, err error) error {
	var versionConflict *VersionConflictError
	var conflict *ConflictError
	if errors.As(err, &versionConflict) || errors.As(err, &conflict) {
		return err
	}
	if mongodriver.IsDuplicateKeyError(err) {
		return &VersionConflictError{AggregateID: doc.ID, ExpectedVersion: expectedVersion, ActualVersion: doc.Version}
	}
	return fmt.Errorf("save %s with expected version %d: %w", resource, expectedVersion, err)
}

// SaveSnapshot is explicit unsupported in FullES; it never reports a fake success.
func (r *FullEventSourcingRepository) SaveSnapshot(context.Context, uuid.UUID, int64, string) error {
	return fmt.Errorf("FullES SaveSnapshot: %w; use SnapshotRepository", ErrUnsupported)
}

// GetEventCount counts events by aggregate_id, never by Mongo _id.
func (r *FullEventSourcingRepository) GetEventCount(ctx context.Context, id uuid.UUID) (int64, error) {
	coll, err := r.eventsCollection(ctx)
	if err != nil {
		return 0, fmt.Errorf("count events: %w", err)
	}
	count, err := coll.CountDocuments(ctx, eventByIDFilter(id))
	if err != nil {
		return 0, fmt.Errorf("count events for aggregate %s: %w", id, err)
	}
	return count, nil
}
