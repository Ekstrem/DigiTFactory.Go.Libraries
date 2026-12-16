package events

type DomainEvent struct{}

func NewDomainEvent(id any, version int64, command any, changed map[string]any, description any, status any, reason string) *DomainEvent {
	return &DomainEvent{}
}

func NewDomainEventFromResult(r any) *DomainEvent { return nil }

func NewDomainEventFromResultChecked(r any) (*DomainEvent, error) {
	return nil, nil
}
