package handlers

import (
	ev "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	res "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func AliasedCalls() {
	_ = ev.NewDomainEventFromResult(nil)               // want "QG-203/QG-213 subset.*events.NewDomainEventFromResult"
	_ = res.NewAggregateResultException(nil, nil, nil) // want "QG-203/QG-213 subset.*result.NewAggregateResultException"
}
