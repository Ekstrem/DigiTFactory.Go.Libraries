package api

import (
	lookalikeevents "example.com/lookalike/events"
	lookalikeresult "example.com/lookalike/result"
	lookaliketactical "example.com/lookalike/tacticalpatterns"
)

func LookalikeCalls() {
	_ = lookaliketactical.Commit(1, 1, nil)
	_ = lookalikeevents.NewDomainEvent(nil, 0, nil, nil, nil, nil, "")
	_ = lookalikeevents.NewDomainEventFromResult(nil)
	_, _ = lookalikeevents.NewDomainEventFromResultChecked(nil)
	_ = lookalikeresult.NewAggregateResultSuccess(nil, nil)
	_ = lookalikeresult.NewAggregateResultException(nil, nil, nil)
	_ = lookalikeresult.NewAggregateResultWithWarnings(nil, nil, nil)
}

func NewDomainEvent()            {}
func NewAggregateResultSuccess() {}

func LocalLookalikes() {
	NewDomainEvent()
	NewAggregateResultSuccess()
}
