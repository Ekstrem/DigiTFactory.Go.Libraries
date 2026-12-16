package events

type DomainEvent struct {
	Name string
}

type DomainEventHandler func(*DomainEvent)

type EventBusProducer interface {
	Publish(event *DomainEvent) error
	PublishAsync(event *DomainEvent) error
}

type EventBusConsumer interface {
	Subscribe(handler DomainEventHandler)
	Unsubscribe(handler DomainEventHandler)
}

type EventBus interface {
	EventBusProducer
	EventBusConsumer
}

type DurableEventBus interface {
	EventBus
	SubscribeDurable(handler DomainEventHandler)
	UnsubscribeDurable(handler DomainEventHandler)
}
