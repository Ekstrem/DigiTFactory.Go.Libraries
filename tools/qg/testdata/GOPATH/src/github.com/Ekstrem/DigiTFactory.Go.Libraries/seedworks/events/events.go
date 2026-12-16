package events

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type DomainEvent struct {
	ResultStatus result.DomainOperationResult
}

type EventBusProducer interface {
	Publish(ctx any, event *DomainEvent) error
	PublishAsync(ctx any, event *DomainEvent) error
}

func NewDomainEvent(id any, version int64, command any, changed map[string]any, description any, status result.DomainOperationResult, reason string) *DomainEvent {
	return &DomainEvent{ResultStatus: status}
}

func NewDomainEventFromResult(r *result.AggregateResult) *DomainEvent { return nil }

func NewDomainEventFromResultChecked(r *result.AggregateResult) (*DomainEvent, error) {
	return nil, nil
}
