package postgres

import (
	"context"

	"github.com/google/uuid"
)

// EventStoreRepository описывает репозиторий Event Store.
type EventStoreRepository interface {
	// GetByID получает все события агрегата по идентификатору.
	GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventEntry, error)

	// GetByIDAndVersion получает событие по идентификатору и версии.
	GetByIDAndVersion(ctx context.Context, id uuid.UUID, version int64) (*DomainEventEntry, error)

	// GetByCorrelationToken получает событие по маркеру корреляции.
	GetByCorrelationToken(ctx context.Context, correlationToken uuid.UUID) (*DomainEventEntry, error)

	// SaveEvent сохраняет событие в Event Store.
	SaveEvent(ctx context.Context, entry *DomainEventEntry) error

	// SaveSnapshot сохраняет snapshot агрегата.
	SaveSnapshot(ctx context.Context, id uuid.UUID, version int64, aggregateJSON string) error

	// GetEventCount возвращает количество событий для агрегата.
	GetEventCount(ctx context.Context, id uuid.UUID) (int, error)
}

// ExpectedVersionEventStoreRepository is an additive optimistic-append
// capability. It is separate from EventStoreRepository so existing external
// implementations remain source-compatible.
type ExpectedVersionEventStoreRepository interface {
	// SaveEventExpected atomically locks the aggregate stream, verifies that
	// COALESCE(MAX(version), 0) equals expectedVersion, and inserts the entry.
	SaveEventExpected(ctx context.Context, entry *DomainEventEntry, expectedVersion int64) error
}

// EventHistoryRepository exposes full ordered history through a resulting
// version (inclusive). GetByIDAndVersion remains the exact raw-event lookup.
type EventHistoryRepository interface {
	GetByIDThroughVersion(ctx context.Context, id uuid.UUID, version int64) ([]DomainEventEntry, error)
}
