package mongo

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
)

func eventByIDFilter(id uuid.UUID) bson.D {
	return bson.D{{Key: aggregateIDField, Value: uuidBinary(id)}}
}

func eventByIDAndVersionFilter(id uuid.UUID, version int64) bson.D {
	return bson.D{
		{Key: aggregateIDField, Value: uuidBinary(id)},
		{Key: versionField, Value: version},
	}
}

// eventHistoryFilter builds inclusive lower/upper history bounds. afterVersion
// is exclusive and throughVersion is inclusive; nil means an open bound.
func eventHistoryFilter(id uuid.UUID, afterVersion, throughVersion *int64) bson.D {
	filter := eventByIDFilter(id)
	if afterVersion != nil || throughVersion != nil {
		versionPredicate := bson.D{}
		if afterVersion != nil {
			versionPredicate = append(versionPredicate, bson.E{Key: "$gt", Value: *afterVersion})
		}
		if throughVersion != nil {
			versionPredicate = append(versionPredicate, bson.E{Key: "$lte", Value: *throughVersion})
		}
		filter = append(filter, bson.E{Key: versionField, Value: versionPredicate})
	}
	return filter
}

func eventsByCorrelationFilter(correlationToken uuid.UUID) bson.D {
	return bson.D{{Key: correlationField, Value: uuidBinary(correlationToken)}}
}

func eventVersionSort() bson.D {
	return bson.D{{Key: versionField, Value: 1}, {Key: documentIDField, Value: 1}}
}

func latestEventSort() bson.D {
	return bson.D{{Key: versionField, Value: -1}, {Key: documentIDField, Value: 1}}
}

func correlationEventSort() bson.D {
	return bson.D{{Key: createdAtField, Value: 1}, {Key: versionField, Value: 1}, {Key: documentIDField, Value: 1}}
}

// eventCursor is satisfied by *mongo.Cursor and permits deterministic unit
// tests for decoding, iteration, close, and cancellation without a live driver.
type eventCursor interface {
	Next(context.Context) bool
	Decode(any) error
	Err() error
	Close(context.Context) error
}

func collectEvents(ctx context.Context, cursor eventCursor) (docs []DomainEventDocument, err error) {
	if cursor == nil {
		return nil, errors.New("decode events: cursor is nil")
	}
	closed := false
	defer func() {
		if closed {
			return
		}
		closed = true
		if closeErr := cursor.Close(context.Background()); err == nil && closeErr != nil {
			err = fmt.Errorf("close events cursor: %w", closeErr)
			docs = nil
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	docs = make([]DomainEventDocument, 0)
	for cursor.Next(ctx) {
		var doc DomainEventDocument
		if err := cursor.Decode(&doc); err != nil {
			return nil, fmt.Errorf("decode event document: %w", err)
		}
		docs = append(docs, doc)
	}
	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	closed = true
	if err := cursor.Close(ctx); err != nil {
		return nil, fmt.Errorf("close events cursor: %w", err)
	}
	return docs, nil
}
