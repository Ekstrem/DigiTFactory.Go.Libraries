package lookalikehandler

import (
	"context"

	lookalikeevents "example.com/projectioncontract/lookalike/events"
	exactevents "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
)

var _ = exactevents.DomainEvent{}

var _ lookalikeevents.DomainEventHandler = LookalikeEventHandler{}

type LookalikeEventHandler struct { // want "QG-304.*LookalikeEventHandler"
	store lookalikeStore
}

type lookalikeStore interface {
	UpsertAsync(ctx context.Context) error
}

func (h LookalikeEventHandler) HandleEvent(ctx context.Context, event *lookalikeevents.DomainEvent) error {
	if event.Version >= 0 {
		return nil
	}
	return h.store.UpsertAsync(ctx)
}
