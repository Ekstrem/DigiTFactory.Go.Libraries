package mongo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// SnapshotReplay explicitly separates a complete snapshot from strictly later
// events. With no eligible snapshot, Snapshot is nil and Tail is the full
// requested history. Tail is always sorted by ascending version.
type SnapshotReplay struct {
	Snapshot *SnapshotDocument
	Tail     []DomainEventDocument
}

// SnapshotRepository implements SnapshotAfterN. Raw GetByID remains a complete
// event history; callers wanting snapshot rehydration use the explicit replay APIs.
type SnapshotRepository struct {
	db     *mongodriver.Database
	opts   Options
	logger *slog.Logger
}

func NewSnapshotRepository(db *mongodriver.Database, opts Options, logger *slog.Logger) *SnapshotRepository {
	opts = opts.withDefaults()
	return &SnapshotRepository{db: db, opts: opts, logger: repositoryLogger(logger)}
}

func (r *SnapshotRepository) full() *FullEventSourcingRepository {
	return NewFullEventSourcingRepository(r.db, r.opts, r.logger)
}

// GetByID returns the full raw stream, never an ambiguous tail presented as full history.
func (r *SnapshotRepository) GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventDocument, error) {
	return r.full().GetByID(ctx, id)
}

func (r *SnapshotRepository) GetByIDThroughVersion(ctx context.Context, id uuid.UUID, version int64) ([]DomainEventDocument, error) {
	return r.full().GetByIDThroughVersion(ctx, id, version)
}

func (r *SnapshotRepository) GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (*DomainEventDocument, error) {
	return r.full().GetByIDAndVersion(ctx, id, version)
}

func (r *SnapshotRepository) GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventDocument, error) {
	return r.full().GetByCorrelationToken(ctx, correlationToken)
}

func (r *SnapshotRepository) GetAllByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) ([]DomainEventDocument, error) {
	return r.full().GetAllByCorrelationToken(ctx, correlationToken)
}

func (r *SnapshotRepository) GetEventCount(ctx context.Context, id uuid.UUID) (int64, error) {
	return r.full().GetEventCount(ctx, id)
}

// SaveEvent appends using the current stream version inside a transaction. At
// every Nth stored-event ordinal it rolls back with ErrSnapshotStateRequired
// because this legacy API cannot supply complete aggregate state.
func (r *SnapshotRepository) SaveEvent(ctx context.Context, doc *DomainEventDocument) error {
	return r.saveEvent(ctx, doc, nil, "")
}

// SaveEventWithState is SaveEvent with the complete state required by an Nth append.
func (r *SnapshotRepository) SaveEventWithState(ctx context.Context, doc *DomainEventDocument, aggregateJSON string) error {
	return r.saveEvent(ctx, doc, nil, aggregateJSON)
}

// SaveEventExpected adds optimistic concurrency and never silently skips an Nth snapshot.
func (r *SnapshotRepository) SaveEventExpected(ctx context.Context, doc *DomainEventDocument, expectedVersion int64) error {
	return r.saveEvent(ctx, doc, &expectedVersion, "")
}

// SaveEventWithStateExpected atomically appends and, at every Nth stored-event
// ordinal, inserts the complete state after applying doc. Non-Nth appends do
// not require or persist aggregateJSON.
func (r *SnapshotRepository) SaveEventWithStateExpected(ctx context.Context, doc *DomainEventDocument, expectedVersion int64, aggregateJSON string) error {
	return r.saveEvent(ctx, doc, &expectedVersion, aggregateJSON)
}

func (r *SnapshotRepository) saveEvent(ctx context.Context, doc *DomainEventDocument, expectedVersion *int64, aggregateJSON string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save snapshot-strategy event: %w", err)
	}
	if r == nil {
		return errors.New("SnapshotRepository is nil")
	}
	if err := r.opts.validate(); err != nil {
		return err
	}
	if err := prepareEventForSave(doc); err != nil {
		return err
	}
	if expectedVersion != nil && (*expectedVersion < 0 || doc.Version <= *expectedVersion) {
		return &InvalidDocumentError{Document: "domain event", Field: "expected_version", Reason: "expected version must be non-negative and less than the new version"}
	}
	events, err := r.full().eventsCollection(ctx)
	if err != nil {
		return fmt.Errorf("save snapshot-strategy event: %w", err)
	}
	snapshots := r.db.Collection(r.opts.SnapshotsCollection)
	err = withMongoTransaction(ctx, r.db, func(sessionContext mongodriver.SessionContext) error {
		expected := int64(0)
		if expectedVersion != nil {
			expected = *expectedVersion
		} else {
			actual, err := currentEventStreamVersion(sessionContext, r.db, r.opts, events, doc.ID)
			if err != nil {
				return err
			}
			if doc.Version <= actual {
				return &VersionConflictError{AggregateID: doc.ID, ExpectedVersion: actual, ActualVersion: actual}
			}
			expected = actual
		}
		if err := advanceEventStream(sessionContext, r.db, r.opts, events, doc, expected); err != nil {
			return err
		}
		count, err := events.CountDocuments(sessionContext, eventByIDFilter(doc.ID))
		if err != nil {
			return fmt.Errorf("read snapshot stream ordinal: %w", err)
		}
		ordinal := count + 1
		if err := validateSnapshotState(doc, ordinal, r.opts.SnapshotInterval, aggregateJSON); err != nil {
			return err
		}
		var snapshot *SnapshotDocument
		if snapshotRequired(ordinal, r.opts.SnapshotInterval) {
			snapshot, err = newSnapshotDocument(doc.ID, doc.Version, aggregateJSON)
			if err != nil {
				return err
			}
		}
		if _, err := events.InsertOne(sessionContext, doc); err != nil {
			return err
		}
		if snapshot != nil {
			if _, err := snapshots.InsertOne(sessionContext, snapshot); err != nil {
				return mapMongoError("snapshot", doc.ID, doc.Version, err)
			}
		}
		return nil
	})
	if err != nil {
		if expectedVersion != nil {
			return expectedVersionError("snapshot-strategy event", doc, *expectedVersion, err)
		}
		if errors.Is(err, ErrSnapshotStateRequired) || errors.Is(err, ErrInvalidState) || errors.Is(err, ErrConflict) {
			return err
		}
		if mongodriver.IsDuplicateKeyError(err) {
			return mapMongoError("event", doc.ID, doc.Version, err)
		}
		return fmt.Errorf("save snapshot-strategy event: %w", err)
	}
	r.logger.Info("SnapshotAfterN: event saved", "aggregateId", doc.ID, "version", doc.Version)
	return nil
}

func snapshotRequired(ordinal int64, interval int) bool {
	return interval > 0 && ordinal > 0 && ordinal%int64(interval) == 0
}

func validateSnapshotState(doc *DomainEventDocument, ordinal int64, interval int, aggregateJSON string) error {
	if interval <= 0 {
		return fmt.Errorf("%w: SnapshotInterval must be positive", ErrInvalidOptions)
	}
	if !snapshotRequired(ordinal, interval) {
		return nil
	}
	if doc == nil {
		return &InvalidDocumentError{Document: "domain event", Field: "document", Reason: "document is nil"}
	}
	if aggregateJSON == "" || len(bytes.TrimSpace([]byte(aggregateJSON))) == 0 {
		return &SnapshotStateRequiredError{AggregateID: doc.ID, Version: doc.Version, Interval: interval}
	}
	if err := validateFullAggregateJSON(aggregateJSON); err != nil {
		return &InvalidStateError{AggregateID: doc.ID, Version: doc.Version, Reason: err.Error()}
	}
	return nil
}

// SaveSnapshot stores an immutable complete JSON object. Repeating the same
// payload at the same key is idempotent; a different payload is ErrConflict.
func (r *SnapshotRepository) SaveSnapshot(ctx context.Context, id uuid.UUID, version int64, aggregateJSON string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save snapshot: %w", err)
	}
	if r == nil {
		return errors.New("SnapshotRepository is nil")
	}
	if err := checkRepositoryContext(ctx, r.db, r.opts); err != nil {
		return fmt.Errorf("save snapshot: %w", err)
	}
	doc, err := newSnapshotDocument(id, version, aggregateJSON)
	if err != nil {
		return err
	}
	coll := r.db.Collection(r.opts.SnapshotsCollection)
	if _, err := coll.InsertOne(ctx, doc); err != nil {
		if !mongodriver.IsDuplicateKeyError(err) {
			return mapMongoError("snapshot", id, version, err)
		}
		var existing SnapshotDocument
		if decodeErr := coll.FindOne(ctx, eventByIDAndVersionFilter(id, version)).Decode(&existing); decodeErr != nil {
			return &ConflictError{Resource: "snapshot", AggregateID: id, Version: version, Cause: err}
		}
		if existing.AggregateJSON != aggregateJSON {
			return &ConflictError{Resource: "snapshot", AggregateID: id, Version: version, Cause: err}
		}
		return nil
	}
	r.logger.Info("Snapshot saved", "aggregateId", id, "version", version)
	return nil
}

// GetSnapshot returns an exact immutable snapshot or ErrNotFound.
func (r *SnapshotRepository) GetSnapshot(ctx context.Context, id uuid.UUID, version int64) (*SnapshotDocument, error) {
	doc, err := r.findSnapshot(ctx, eventByIDAndVersionFilter(id, version), nil)
	if err != nil {
		return nil, mapMongoError("snapshot", id, version, err)
	}
	return doc, nil
}

// GetLatestSnapshot returns nil, nil when the aggregate has no snapshot.
func (r *SnapshotRepository) GetLatestSnapshot(ctx context.Context, id uuid.UUID) (*SnapshotDocument, error) {
	doc, err := r.findSnapshot(ctx, eventByIDFilter(id), latestSnapshotSort())
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return nil, nil
	}
	return doc, err
}

// GetSnapshotThroughVersion returns the newest eligible snapshot, or nil, nil.
func (r *SnapshotRepository) GetSnapshotThroughVersion(ctx context.Context, id uuid.UUID, version int64) (*SnapshotDocument, error) {
	filter := eventHistoryFilter(id, nil, &version)
	doc, err := r.findSnapshot(ctx, filter, latestSnapshotSort())
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return nil, nil
	}
	return doc, err
}

func latestSnapshotSort() bson.D {
	return bson.D{{Key: versionField, Value: -1}, {Key: documentIDField, Value: 1}}
}

func (r *SnapshotRepository) findSnapshot(ctx context.Context, filter any, sort bson.D) (*SnapshotDocument, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("get snapshot: %w", err)
	}
	if r == nil {
		return nil, errors.New("SnapshotRepository is nil")
	}
	if err := checkRepositoryContext(ctx, r.db, r.opts); err != nil {
		return nil, fmt.Errorf("get snapshot: %w", err)
	}
	findOptions := options.FindOne()
	if sort != nil {
		findOptions.SetSort(sort)
	}
	var doc SnapshotDocument
	if err := r.db.Collection(r.opts.SnapshotsCollection).FindOne(ctx, filter, findOptions).Decode(&doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

// GetLatestSnapshotReplay returns the latest snapshot and only strictly later events.
func (r *SnapshotRepository) GetLatestSnapshotReplay(ctx context.Context, id uuid.UUID) (SnapshotReplay, error) {
	snapshot, err := r.GetLatestSnapshot(ctx, id)
	if err != nil {
		return SnapshotReplay{}, fmt.Errorf("get latest snapshot replay: %w", err)
	}
	return r.getSnapshotReplay(ctx, id, snapshot, nil)
}

// GetSnapshotReplayThroughVersion uses the newest snapshot <= version and tail
// events in (snapshot.Version, version]. Without one, all events <= version are returned.
func (r *SnapshotRepository) GetSnapshotReplayThroughVersion(ctx context.Context, id uuid.UUID, version int64) (SnapshotReplay, error) {
	snapshot, err := r.GetSnapshotThroughVersion(ctx, id, version)
	if err != nil {
		return SnapshotReplay{}, fmt.Errorf("get historical snapshot replay: %w", err)
	}
	return r.getSnapshotReplay(ctx, id, snapshot, &version)
}

func (r *SnapshotRepository) getSnapshotReplay(ctx context.Context, id uuid.UUID, snapshot *SnapshotDocument, throughVersion *int64) (SnapshotReplay, error) {
	var afterVersion *int64
	if snapshot != nil {
		afterVersion = &snapshot.Version
	}
	full := r.full()
	coll, err := full.eventsCollection(ctx)
	if err != nil {
		return SnapshotReplay{}, fmt.Errorf("get snapshot replay tail: %w", err)
	}
	tail, err := full.findEvents(ctx, coll, eventHistoryFilter(id, afterVersion, throughVersion), eventVersionSort())
	if err != nil {
		return SnapshotReplay{}, fmt.Errorf("get snapshot replay tail: %w", err)
	}
	return SnapshotReplay{Snapshot: snapshot, Tail: tail}, nil
}
