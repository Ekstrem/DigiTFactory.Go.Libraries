package mongo

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// eventStreamHead is an internal optimistic-concurrency guard. Unlike events,
// exactly one head exists per aggregate, so advancing it serializes expected-
// version transactions even when contenders append different event versions.
type eventStreamHead struct {
	ObjectID    primitive.ObjectID `bson:"_id"`
	AggregateID primitive.Binary   `bson:"aggregate_id"`
	Version     int64              `bson:"version"`
}

func streamHeadsCollectionName(opts Options) string {
	return opts.EventsCollection + "_heads"
}

func streamHeadIndexModel() mongodriver.IndexModel {
	return mongodriver.IndexModel{
		Keys:    bson.D{{Key: aggregateIDField, Value: 1}},
		Options: indexOptions("uniq_event_stream_aggregate", true),
	}
}

// indexOptions is kept small so internal and public index declarations share
// the same explicit-name/unique construction without exposing another API.
func indexOptions(name string, unique bool) *options.IndexOptions {
	return options.Index().SetName(name).SetUnique(unique)
}

// advanceEventStream atomically compares and advances the per-aggregate head.
// The caller inserts the event in the same transaction. Direct SaveEvent users
// are reconciled through MAX(event.version), while expected-version writers are
// serialized through the head's (ObjectID, version) conditional update.
func advanceEventStream(ctx context.Context, db *mongodriver.Database, opts Options, events *mongodriver.Collection, doc *DomainEventDocument, expectedVersion int64) error {
	heads := db.Collection(streamHeadsCollectionName(opts))
	var head eventStreamHead
	headErr := heads.FindOne(ctx, eventByIDFilter(doc.ID)).Decode(&head)
	headExists := headErr == nil
	if headErr != nil && !errors.Is(headErr, mongodriver.ErrNoDocuments) {
		return fmt.Errorf("read event stream head: %w", headErr)
	}
	actualVersion, err := currentEventVersion(ctx, events, doc.ID)
	if err != nil {
		return err
	}
	if headExists && head.Version > actualVersion {
		actualVersion = head.Version
	}
	if actualVersion != expectedVersion {
		return &VersionConflictError{AggregateID: doc.ID, ExpectedVersion: expectedVersion, ActualVersion: actualVersion}
	}
	if !headExists {
		head = eventStreamHead{ObjectID: primitive.NewObjectID(), AggregateID: uuidBinary(doc.ID), Version: doc.Version}
		if _, err := heads.InsertOne(ctx, &head); err != nil {
			return fmt.Errorf("insert event stream head: %w", err)
		}
		return nil
	}
	result, err := heads.UpdateOne(ctx,
		bson.D{{Key: documentIDField, Value: head.ObjectID}, {Key: versionField, Value: head.Version}},
		bson.D{{Key: "$set", Value: bson.D{{Key: versionField, Value: doc.Version}}}},
	)
	if err != nil {
		return fmt.Errorf("advance event stream head: %w", err)
	}
	if result.MatchedCount != 1 {
		actual, readErr := currentStreamHeadVersion(ctx, heads, doc.ID)
		if readErr != nil {
			return errors.Join(fmt.Errorf("event stream head changed during append"), readErr)
		}
		return &VersionConflictError{AggregateID: doc.ID, ExpectedVersion: expectedVersion, ActualVersion: actual}
	}
	return nil
}

func currentEventStreamVersion(ctx context.Context, db *mongodriver.Database, opts Options, events *mongodriver.Collection, id uuid.UUID) (int64, error) {
	actualVersion, err := currentEventVersion(ctx, events, id)
	if err != nil {
		return 0, err
	}
	headVersion, err := currentStreamHeadVersion(ctx, db.Collection(streamHeadsCollectionName(opts)), id)
	if err != nil {
		return 0, err
	}
	if headVersion > actualVersion {
		actualVersion = headVersion
	}
	return actualVersion, nil
}

func currentStreamHeadVersion(ctx context.Context, heads *mongodriver.Collection, id uuid.UUID) (int64, error) {
	var head eventStreamHead
	if err := heads.FindOne(ctx, eventByIDFilter(id)).Decode(&head); err != nil {
		if errors.Is(err, mongodriver.ErrNoDocuments) {
			return 0, nil
		}
		return 0, err
	}
	return head.Version, nil
}
