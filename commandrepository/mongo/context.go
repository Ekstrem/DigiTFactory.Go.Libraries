package mongo

import (
	"context"
	"fmt"
	"log/slog"

	"go.mongodb.org/mongo-driver/bson"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// EnsureIndexes creates compatible indexes and is safe to call repeatedly.
// Event and snapshot uniqueness is (aggregate_id, version); _id remains an
// independent ObjectID. StateOnly has one current document per aggregate_id.
func EnsureIndexes(ctx context.Context, db *mongodriver.Database, opts Options, logger *slog.Logger) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("ensure MongoDB indexes: %w", err)
	}
	opts = opts.withDefaults()
	if err := checkRepositoryContext(ctx, db, opts); err != nil {
		return fmt.Errorf("ensure MongoDB indexes: %w", err)
	}
	if _, err := db.Collection(opts.EventsCollection).Indexes().CreateMany(ctx, eventIndexModels()); err != nil {
		return fmt.Errorf("create events indexes: %w", err)
	}
	if _, err := db.Collection(streamHeadsCollectionName(opts)).Indexes().CreateOne(ctx, streamHeadIndexModel()); err != nil {
		return fmt.Errorf("create event stream heads index: %w", err)
	}
	if _, err := db.Collection(opts.SnapshotsCollection).Indexes().CreateOne(ctx, snapshotIndexModel()); err != nil {
		return fmt.Errorf("create snapshots index: %w", err)
	}
	if _, err := db.Collection(opts.StatesCollection).Indexes().CreateOne(ctx, stateIndexModel()); err != nil {
		return fmt.Errorf("create states index: %w", err)
	}
	repositoryLogger(logger).Info("MongoDB indexes ensured", "events", opts.EventsCollection, "snapshots", opts.SnapshotsCollection, "states", opts.StatesCollection)
	return nil
}

func eventIndexModels() []mongodriver.IndexModel {
	return []mongodriver.IndexModel{
		{
			Keys:    bson.D{{Key: aggregateIDField, Value: 1}, {Key: versionField, Value: 1}},
			Options: options.Index().SetName("uniq_event_aggregate_version").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: correlationField, Value: 1}, {Key: createdAtField, Value: 1}},
			Options: options.Index().SetName("idx_event_correlation_created"),
		},
		{
			Keys:    bson.D{{Key: createdAtField, Value: 1}},
			Options: options.Index().SetName("idx_event_created_at"),
		},
	}
}

func snapshotIndexModel() mongodriver.IndexModel {
	return mongodriver.IndexModel{
		Keys:    bson.D{{Key: aggregateIDField, Value: 1}, {Key: versionField, Value: 1}},
		Options: options.Index().SetName("uniq_snapshot_aggregate_version").SetUnique(true),
	}
}

func stateIndexModel() mongodriver.IndexModel {
	return mongodriver.IndexModel{
		Keys:    bson.D{{Key: aggregateIDField, Value: 1}},
		Options: options.Index().SetName("uniq_state_aggregate").SetUnique(true),
	}
}
