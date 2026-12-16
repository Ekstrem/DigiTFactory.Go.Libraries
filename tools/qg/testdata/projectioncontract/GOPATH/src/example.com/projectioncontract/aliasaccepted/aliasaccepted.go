package aliasaccepted

import (
	"context"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
)

type baseHandler struct{}

func (baseHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	if event.Version >= 0 {
		return nil
	}
	return nil
}

type AliasedEventHandler = baseHandler

type FrameworkEventHandler = events.DomainEventHandler

type InterfaceEventHandler interface {
	HandleEvent(ctx context.Context, event *events.DomainEvent) error
}
