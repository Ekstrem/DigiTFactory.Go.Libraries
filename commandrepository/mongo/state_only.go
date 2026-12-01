package mongo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// StateStore is the additive current-state capability of StateOnlyRepository.
// AggregateJSON must always contain the complete aggregate, never an event diff.
type StateStore interface {
	SaveState(ctx context.Context, entry *AggregateStateDocument, expectedVersion int64) error
	LoadState(ctx context.Context, id uuid.UUID) (*AggregateStateDocument, error)
}

// StateOnlyRepository stores one complete current aggregate document and no event history.
type StateOnlyRepository struct {
	db     *mongodriver.Database
	opts   Options
	logger *slog.Logger
}

func NewStateOnlyRepository(db *mongodriver.Database, opts Options, logger *slog.Logger) *StateOnlyRepository {
	return &StateOnlyRepository{db: db, opts: opts.withDefaults(), logger: repositoryLogger(logger)}
}

func (r *StateOnlyRepository) GetByID(context.Context, uuid.UUID) ([]DomainEventDocument, error) {
	return nil, fmt.Errorf("StateOnly GetByID: %w; use LoadState", ErrUnsupported)
}

func (r *StateOnlyRepository) GetByIDAndVersion(context.Context, uuid.UUID, int64) (*DomainEventDocument, error) {
	return nil, fmt.Errorf("StateOnly GetByIDAndVersion: %w; use LoadState", ErrUnsupported)
}

func (r *StateOnlyRepository) GetByCorrelationToken(context.Context, uuid.UUID) (*DomainEventDocument, error) {
	return nil, fmt.Errorf("StateOnly GetByCorrelationToken: %w; StateOnly stores no correlation history", ErrUnsupported)
}

// SaveEvent never mislabels ChangedValueObjectsJSON as complete aggregate state.
func (r *StateOnlyRepository) SaveEvent(context.Context, *DomainEventDocument) error {
	return fmt.Errorf("StateOnly SaveEvent: %w; use SaveState with complete AggregateJSON", ErrUnsupported)
}

func (r *StateOnlyRepository) SaveSnapshot(context.Context, uuid.UUID, int64, string) error {
	return fmt.Errorf("StateOnly SaveSnapshot: %w; use SnapshotRepository", ErrUnsupported)
}

func (r *StateOnlyRepository) GetEventCount(context.Context, uuid.UUID) (int64, error) {
	return 0, fmt.Errorf("StateOnly GetEventCount: %w; current state is not event history", ErrUnsupported)
}

// SaveState atomically checks expectedVersion and stores the complete state.
// Expected version zero inserts a new aggregate; positive versions use one
// conditional update. Concurrent contenders therefore have exactly one winner.
func (r *StateOnlyRepository) SaveState(ctx context.Context, entry *AggregateStateDocument, expectedVersion int64) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("save aggregate state: %w", err)
	}
	if entry == nil {
		return &InvalidStateError{Reason: "state document is nil"}
	}
	if entry.ID == uuid.Nil {
		return &InvalidStateError{Version: entry.Version, Reason: "aggregate UUID is nil"}
	}
	if expectedVersion < 0 {
		return &InvalidStateError{AggregateID: entry.ID, Version: entry.Version, Reason: "expected version cannot be negative"}
	}
	if entry.Version <= expectedVersion {
		return &InvalidStateError{AggregateID: entry.ID, Version: entry.Version, Reason: fmt.Sprintf("new version must be greater than expected version %d", expectedVersion)}
	}
	if err := validateFullAggregateJSON(entry.AggregateJSON); err != nil {
		return &InvalidStateError{AggregateID: entry.ID, Version: entry.Version, Reason: err.Error()}
	}
	if r == nil {
		return errors.New("StateOnlyRepository is nil")
	}
	if err := checkRepositoryContext(ctx, r.db, r.opts); err != nil {
		return fmt.Errorf("save aggregate state: %w", err)
	}
	entry.UpdatedAt = time.Now().UTC()
	coll := r.db.Collection(r.opts.StatesCollection)
	if expectedVersion == 0 {
		if entry.ObjectID.IsZero() {
			entry.ObjectID = primitive.NewObjectID()
		}
		if err := validateStateDocument(entry); err != nil {
			return err
		}
		if _, err := coll.InsertOne(ctx, entry); err != nil {
			if !mongodriver.IsDuplicateKeyError(err) {
				return mapMongoError("aggregate state", entry.ID, entry.Version, err)
			}
			actualVersion, versionErr := currentStateVersion(ctx, coll, entry.ID)
			if versionErr != nil {
				return fmt.Errorf("resolve state insert conflict: %w", errors.Join(err, versionErr))
			}
			return &VersionConflictError{AggregateID: entry.ID, ExpectedVersion: expectedVersion, ActualVersion: actualVersion}
		}
		r.logger.Info("StateOnly: full state inserted", "aggregateId", entry.ID, "version", entry.Version)
		return nil
	}

	filter := eventByIDAndVersionFilter(entry.ID, expectedVersion)
	update := bson.D{{Key: "$set", Value: bson.D{
		{Key: versionField, Value: entry.Version},
		{Key: aggregateJSONField, Value: entry.AggregateJSON},
		{Key: updatedAtField, Value: entry.UpdatedAt},
	}}}
	var updated AggregateStateDocument
	err := coll.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&updated)
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		actualVersion, versionErr := currentStateVersion(ctx, coll, entry.ID)
		if versionErr != nil {
			return fmt.Errorf("resolve state update conflict: %w", errors.Join(err, versionErr))
		}
		return &VersionConflictError{AggregateID: entry.ID, ExpectedVersion: expectedVersion, ActualVersion: actualVersion}
	}
	if err != nil {
		return fmt.Errorf("update aggregate state with expected version %d: %w", expectedVersion, err)
	}
	*entry = updated
	r.logger.Info("StateOnly: full state updated", "aggregateId", entry.ID, "version", entry.Version, "expectedVersion", expectedVersion)
	return nil
}

// LoadState returns the complete current aggregate or a typed not-found error.
func (r *StateOnlyRepository) LoadState(ctx context.Context, id uuid.UUID) (*AggregateStateDocument, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("load aggregate state: %w", err)
	}
	if r == nil {
		return nil, errors.New("StateOnlyRepository is nil")
	}
	if err := checkRepositoryContext(ctx, r.db, r.opts); err != nil {
		return nil, fmt.Errorf("load aggregate state: %w", err)
	}
	var doc AggregateStateDocument
	if err := r.db.Collection(r.opts.StatesCollection).FindOne(ctx, eventByIDFilter(id)).Decode(&doc); err != nil {
		return nil, mapMongoError("aggregate state", id, 0, err)
	}
	return &doc, nil
}

func currentStateVersion(ctx context.Context, coll *mongodriver.Collection, id uuid.UUID) (int64, error) {
	var current struct {
		Version int64 `bson:"version"`
	}
	err := coll.FindOne(ctx, eventByIDFilter(id), options.FindOne().SetProjection(bson.D{{Key: versionField, Value: 1}})).Decode(&current)
	if errors.Is(err, mongodriver.ErrNoDocuments) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return current.Version, nil
}

// validateFullAggregateJSON rejects event fragments that are not JSON objects,
// null, arrays, scalars, empty input, and malformed JSON.
func validateFullAggregateJSON(aggregateJSON string) error {
	trimmed := bytes.TrimSpace([]byte(aggregateJSON))
	if len(trimmed) == 0 {
		return errors.New("full aggregate JSON is empty")
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return fmt.Errorf("full aggregate JSON must be an object: %w", err)
	}
	if object == nil {
		return errors.New("full aggregate JSON must be a non-null object")
	}
	return nil
}
