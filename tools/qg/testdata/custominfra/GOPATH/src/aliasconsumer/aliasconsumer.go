package aliasconsumer

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
)

type EventBus = events.EventBus
type EventBusConsumer = events.EventBusConsumer
type EventBusProducer = events.EventBusProducer
type DurableEventBus = events.DurableEventBus
type EventStoreRepository = postgres.EventStoreRepository
