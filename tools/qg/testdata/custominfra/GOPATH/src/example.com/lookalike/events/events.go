package events

type DomainEvent struct {
	Name string
}

type EventBus interface {
	Emit(*DomainEvent) error
}
