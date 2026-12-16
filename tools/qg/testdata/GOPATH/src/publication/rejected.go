package publication

import (
	alias "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func DirectException(bus alias.EventBusProducer) error {
	return bus.Publish(nil, alias.NewDomainEvent(nil, 1, nil, nil, nil, result.Exception, "")) // want "QG-112.*Exception"
}

func LocalUnknown(bus alias.EventBusProducer) error {
	event := alias.NewDomainEvent(nil, 1, nil, nil, nil, result.Unknown, "")
	return bus.PublishAsync(nil, event) // want "QG-112.*Unknown"
}

func CompositeException(bus alias.EventBusProducer) error {
	return bus.Publish(nil, &alias.DomainEvent{ResultStatus: result.Exception}) // want "QG-112.*Exception"
}

func ResultStatusCopy(bus alias.EventBusProducer, operation *result.AggregateResult) error {
	return bus.Publish(nil, &alias.DomainEvent{ResultStatus: operation.ResultStatus}) // want "QG-112.*AggregateResult"
}

func LocalResultStatusCopy(bus alias.EventBusProducer, operation *result.AggregateResult) error {
	event := &alias.DomainEvent{ResultStatus: operation.ResultStatus}
	return bus.Publish(nil, event) // want "QG-112.*AggregateResult"
}

func LocalStatusFlow(bus alias.EventBusProducer, operation *result.AggregateResult) error {
	status := operation.ResultStatus
	var event = &alias.DomainEvent{ResultStatus: status}
	return bus.Publish(nil, event) // want "QG-112.*AggregateResult"
}

func LocalDirectException(bus alias.EventBusProducer) error {
	status := result.Exception
	event := &alias.DomainEvent{ResultStatus: status}
	return bus.Publish(nil, event) // want "QG-112.*Exception"
}

func ManualEventUsesResult(bus alias.EventBusProducer, operation *result.AggregateResult) error {
	return bus.Publish(nil, alias.NewDomainEvent(operation, 1, nil, nil, nil, result.Success, "")) // want "QG-112.*AggregateResult"
}

func LegacyConversion(bus alias.EventBusProducer, operation *result.AggregateResult) error {
	return bus.Publish(nil, alias.NewDomainEventFromResult(operation)) // want "QG-112.*unchecked"
}

func LegacyConversionThroughLocal(bus alias.EventBusProducer, operation *result.AggregateResult) error {
	event := alias.NewDomainEventFromResult(operation)
	return bus.Publish(nil, event) // want "QG-112.*unchecked"
}

func ConcreteException(bus ConcreteBus) error {
	return bus.Publish(nil, alias.NewDomainEvent(nil, 1, nil, nil, nil, result.Exception, "")) // want "QG-112.*Exception"
}

func AddressableValuePointerReceiverException(bus PointerReceiverBus) error {
	return bus.Publish(nil, alias.NewDomainEvent(nil, 1, nil, nil, nil, result.Exception, "")) // want "QG-112.*Exception"
}
