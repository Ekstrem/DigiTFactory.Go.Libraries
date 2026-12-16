package consumer

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
)

type Order struct {
	ID string
}

type LocalBus struct{} // want "QG-301.*EventBus"

func (LocalBus) Publish(*events.DomainEvent) error      { return nil }
func (LocalBus) PublishAsync(*events.DomainEvent) error { return nil }
func (LocalBus) Subscribe(events.DomainEventHandler)    {}
func (LocalBus) Unsubscribe(events.DomainEventHandler)  {}

type DurableBus struct{} // want "QG-301.*DurableEventBus"

func (DurableBus) Publish(*events.DomainEvent) error            { return nil }
func (DurableBus) PublishAsync(*events.DomainEvent) error       { return nil }
func (DurableBus) Subscribe(events.DomainEventHandler)          {}
func (DurableBus) Unsubscribe(events.DomainEventHandler)        {}
func (DurableBus) SubscribeDurable(events.DomainEventHandler)   {}
func (DurableBus) UnsubscribeDurable(events.DomainEventHandler) {}

type CustomEventStore struct{} // want "QG-301.*EventStoreRepository"

func (CustomEventStore) GetByID(string) ([]string, error) { return nil, nil }
func (CustomEventStore) SaveEvent(string, string) error   { return nil }

var _ postgres.EventStoreRepository = CustomEventStore{}

type EventStoreRepository struct{} // want "QG-106.*EventStoreRepository"

func (EventStoreRepository) GetByID(string) ([]string, error) { return nil, nil }
func (EventStoreRepository) SaveEvent(string, string) error   { return nil }

var _ postgres.EventStoreRepository = EventStoreRepository{}

type ProducerOnly struct{}

func (ProducerOnly) Publish(*events.DomainEvent) error      { return nil }
func (ProducerOnly) PublishAsync(*events.DomainEvent) error { return nil }

// Generic repository implementations are an explicit analyzer limit.
type GenericRepository[T any] struct{}

func (GenericRepository[T]) GetByID(string) ([]string, error) { return nil, nil }
func (GenericRepository[T]) SaveEvent(string, string) error   { return nil }

var _ postgres.EventStoreRepository = GenericRepository[string]{}
