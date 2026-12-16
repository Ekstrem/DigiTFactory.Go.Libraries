package application

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type Order struct {
	ID uuid.UUID
}

func (o Order) ID() uuid.UUID { return o.ID }

func DomainCalls() {
	order := Order{}
	_ = events.NewDomainEvent(nil, 0, nil, nil, nil, result.Success, "")
	_ = events.NewDomainEventFromResult(nil)
	_, _ = events.NewDomainEventFromResultChecked(nil)
	_ = result.NewAggregateResultSuccess(nil, nil)
	_ = result.NewAggregateResultException(nil, nil, nil)
	_ = result.NewAggregateResultWithWarnings(nil, nil, nil)
	_ = tacticalpatterns.Commit(order, order, nil)
}
