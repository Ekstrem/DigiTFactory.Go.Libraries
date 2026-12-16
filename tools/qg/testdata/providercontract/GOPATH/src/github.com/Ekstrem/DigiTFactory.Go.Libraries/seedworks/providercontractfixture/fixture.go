package providercontractfixture

// EventStoreRepository mimics the framework event-store port.
type EventStoreRepository interface {
	SaveEvent() error
	SaveEventAsync() error
	SaveEventExpected() error
	Upsert() error
	UpsertAsync() error
}

// AnemicModelRepository mimics the framework repository port.
type AnemicModelRepository interface{}

// EventBus mimics the framework publication port.
type EventBus interface {
	Publish() error
	PublishAsync() error
}

// EventBusProducer mimics the framework producer port.
type EventBusProducer interface {
	Publish() error
}

// These invalid legacy names exercise the framework skip.
type AggregateProvider struct{}

type Notifier struct{}

type BusAdapter struct{}
