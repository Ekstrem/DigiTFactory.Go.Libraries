package custominfraskip

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"

type EventBusConsumer interface{}

type TestBus struct{}

func (TestBus) Publish(*events.DomainEvent) error      { return nil }
func (TestBus) PublishAsync(*events.DomainEvent) error { return nil }
func (TestBus) Subscribe(events.DomainEventHandler)    {}
func (TestBus) Unsubscribe(events.DomainEventHandler)  {}
