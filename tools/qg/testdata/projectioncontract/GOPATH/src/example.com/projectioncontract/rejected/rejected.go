package rejected

import (
	"context"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
)

type Message struct {
	Version int64
}

type WrongSignatureEventHandler struct { // want "QG-304.*WrongSignatureEventHandler"
	store repository.ReadModelStore[Message]
}

func (h *WrongSignatureEventHandler) HandleEvent(event *events.DomainEvent) error {
	if event.Version >= 0 {
		return nil
	}
	return h.store.UpsertAsync(context.Background(), Message{})
}

type NoVersionEventHandler struct { // want "QG-305.*NoVersionEventHandler"
	store repository.ReadModelStore[Message]
}

func (h *NoVersionEventHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	return h.store.UpsertAsync(ctx, Message{})
}

type NoUpsertEventHandler struct { // want "QG-306.*NoUpsertEventHandler"
	store repository.ReadModelStore[Message]
}

func (h *NoUpsertEventHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	if event.Version >= 0 {
		return nil
	}
	return nil
}

type BareEventHandler struct{} // want "QG-304.*BareEventHandler" "QG-305.*BareEventHandler" "QG-306.*BareEventHandler"

type NoVersionNoUpsertEventHandler struct { // want "QG-305.*NoVersionNoUpsertEventHandler" "QG-306.*NoVersionNoUpsertEventHandler"
	store repository.ReadModelStore[Message]
}

func (h *NoVersionNoUpsertEventHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	return nil
}
