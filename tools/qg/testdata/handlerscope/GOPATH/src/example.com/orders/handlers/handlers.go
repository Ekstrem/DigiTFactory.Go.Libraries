package handlers

import (
	"example.com/orders/domain"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
)

func CommitDirect(order domain.Order) {
	_ = tacticalpatterns.Commit(order, order, nil) // want "QG-203/QG-213 subset.*tacticalpatterns.Commit"
}

func EventFactories() {
	_ = events.NewDomainEvent(nil, 0, nil, nil, nil, result.Success, "") // want "QG-203/QG-213 subset.*events.NewDomainEvent"
	_ = events.NewDomainEventFromResult(nil)                             // want "QG-203/QG-213 subset.*events.NewDomainEventFromResult"
	_, _ = events.NewDomainEventFromResultChecked(nil)                   // want "QG-203/QG-213 subset.*events.NewDomainEventFromResultChecked"
}

func RawResults() *result.AggregateResult {
	_ = result.NewAggregateResultSuccess(nil, nil)              // want "QG-203/QG-213 subset.*result.NewAggregateResultSuccess"
	_ = result.NewAggregateResultException(nil, nil, nil)       // want "QG-203/QG-213 subset.*result.NewAggregateResultException"
	return result.NewAggregateResultWithWarnings(nil, nil, nil) // want "QG-203/QG-213 subset.*result.NewAggregateResultWithWarnings"
}
