package domain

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

type CreateOrder struct {
	ID uuid.UUID
}

func Execute(id uuid.UUID) *result.AggregateResult {
	order := Order{ID: id}
	_ = events.NewDomainEvent(nil, 0, nil, nil, nil, result.Success, "")
	_ = events.NewDomainEventFromResult(nil)
	_, _ = events.NewDomainEventFromResultChecked(nil)
	_ = result.NewAggregateResultSuccess(nil, nil)
	_ = result.NewAggregateResultException(nil, nil, nil)
	_ = result.NewAggregateResultWithWarnings(nil, nil, nil)
	return tacticalpatterns.Commit(order, order, nil)
}
