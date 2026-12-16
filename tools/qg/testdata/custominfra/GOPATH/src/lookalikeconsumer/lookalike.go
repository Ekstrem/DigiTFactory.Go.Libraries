package lookalikeconsumer

import (
	lookalikeevents "example.com/lookalike/events"
	lookalikepostgres "example.com/lookalike/postgres"
)

type LocalBus struct{}

func (LocalBus) Emit(*lookalikeevents.DomainEvent) error { return nil }

type LocalStore struct{}

func (LocalStore) Store(string) error { return nil }

type EventBus = lookalikeevents.EventBus
type EventStoreRepository = lookalikepostgres.EventStoreRepository

var _ lookalikeevents.EventBus = LocalBus{}
var _ lookalikepostgres.EventStoreRepository = LocalStore{}
