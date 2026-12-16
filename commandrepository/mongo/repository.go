package mongo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"
	"github.com/google/uuid"
	mongodriver "go.mongodb.org/mongo-driver/mongo"
)

// EventStoreRepository retains the original MongoDB raw event-store contract.
type EventStoreRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventDocument, error)
	GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (*DomainEventDocument, error)
	GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventDocument, error)
	SaveEvent(ctx context.Context, doc *DomainEventDocument) error
	SaveSnapshot(ctx context.Context, id uuid.UUID, version int64, aggregateJSON string) error
	GetEventCount(ctx context.Context, id uuid.UUID) (int64, error)
}

// NewRepository selects a strategy without silently falling back to FullES.
// The concrete value also implements the additive expected-version, snapshot
// replay, or StateStore capability appropriate to the selected strategy.
func NewRepository(db *mongodriver.Database, opts Options, logger *slog.Logger) (EventStoreRepository, error) {
	opts = opts.withDefaults()
	if err := opts.validate(); err != nil {
		return nil, err
	}
	switch opts.Strategy {
	case commandrepository.FullEventSourcing:
		return NewFullEventSourcingRepository(db, opts, logger), nil
	case commandrepository.SnapshotAfterN:
		return NewSnapshotRepository(db, opts, logger), nil
	case commandrepository.StateOnly:
		return NewStateOnlyRepository(db, opts, logger), nil
	default:
		return nil, fmt.Errorf("%w: unknown strategy %d", ErrInvalidOptions, opts.Strategy)
	}
}

func repositoryLogger(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.Default()
	}
	return logger
}

func checkRepositoryContext(ctx context.Context, db *mongodriver.Database, opts Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := opts.validate(); err != nil {
		return err
	}
	if db == nil {
		return errors.New("mongo event store: database is nil")
	}
	return nil
}

// withMongoTransaction requires a replica set or sharded cluster. It uses the
// driver's transaction retry handling and never converts transaction failures
// into successful writes.
func withMongoTransaction(ctx context.Context, db *mongodriver.Database, operation func(mongodriver.SessionContext) error) error {
	session, err := db.Client().StartSession()
	if err != nil {
		return fmt.Errorf("start MongoDB session: %w", err)
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(sessionContext mongodriver.SessionContext) (any, error) {
		if err := operation(sessionContext); err != nil {
			return nil, err
		}
		return nil, nil
	})
	if err != nil {
		return fmt.Errorf("MongoDB transaction: %w", err)
	}
	return nil
}
