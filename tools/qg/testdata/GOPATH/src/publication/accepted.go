package publication

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func Checked(bus events.EventBusProducer, operation *result.AggregateResult) error {
	event, err := events.NewDomainEventFromResultChecked(operation)
	if err != nil {
		return err
	}
	return bus.Publish(nil, event)
}

func CheckedWithoutErrorFlow(bus events.EventBusProducer, operation *result.AggregateResult) error {
	event, _ := events.NewDomainEventFromResultChecked(operation)
	return bus.PublishAsync(nil, event)
}

func ExplicitSuccess(bus events.EventBusProducer) error {
	return bus.Publish(nil, events.NewDomainEvent(nil, 1, nil, nil, nil, result.Success, ""))
}

func ExplicitWarningsThroughLocal(bus events.EventBusProducer) error {
	event := events.NewDomainEvent(nil, 1, nil, nil, nil, result.WithWarnings, "warning")
	return bus.Publish(nil, event)
}

func UnknownEventIsOutsideLimitedProof(bus events.EventBusProducer, event *events.DomainEvent) error {
	return bus.Publish(nil, event)
}

func UnknownFactoryIsOutsideLimitedProof(bus events.EventBusProducer, operation *result.AggregateResult) error {
	return bus.Publish(nil, eventFactory(operation))
}

func eventFactory(operation *result.AggregateResult) *events.DomainEvent { return nil }

type ConcreteBus struct{}

func (ConcreteBus) Publish(ctx any, event *events.DomainEvent) error      { return nil }
func (ConcreteBus) PublishAsync(ctx any, event *events.DomainEvent) error { return nil }

func ConcreteChecked(bus ConcreteBus, operation *result.AggregateResult) error {
	event, err := events.NewDomainEventFromResultChecked(operation)
	if err != nil {
		return err
	}
	return bus.Publish(nil, event)
}

type PointerReceiverBus struct{}

func (*PointerReceiverBus) Publish(ctx any, event *events.DomainEvent) error      { return nil }
func (*PointerReceiverBus) PublishAsync(ctx any, event *events.DomainEvent) error { return nil }

func AddressableValueUsesPointerReceiverBus(bus PointerReceiverBus, operation *result.AggregateResult) error {
	event, err := events.NewDomainEventFromResultChecked(operation)
	if err != nil {
		return err
	}
	return bus.Publish(nil, event)
}

type LookalikeBus struct{}

func (LookalikeBus) Publish(ctx any, event *events.DomainEvent) error { return nil }

func IncompleteLookalikeIsIgnored(bus LookalikeBus) error {
	return bus.Publish(nil, events.NewDomainEvent(nil, 1, nil, nil, nil, result.Exception, ""))
}
