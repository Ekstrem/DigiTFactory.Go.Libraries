package accepted

import (
	"context"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
)

type Message struct {
	Version int64
}

type PointerEventHandler struct {
	store repository.ReadModelStore[Message]
}

func (h *PointerEventHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	existing := Message{Version: event.Version}
	if existing.Version >= event.Version {
		return nil
	}
	return h.store.UpsertAsync(ctx, Message{Version: event.Version})
}

type upsertStore interface {
	Upsert(ctx context.Context, model Message) error
}

type ValueEventHandler struct {
	store upsertStore
}

func (h ValueEventHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	if event.Version > 0 {
		return h.store.Upsert(ctx, Message{Version: event.Version})
	}
	return nil
}

type versionedModel struct{}

func (versionedModel) Version() int64 { return 0 }

type MethodVersionEventHandler struct {
	store repository.ReadModelStore[versionedModel]
}

func (h *MethodVersionEventHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	var existing versionedModel
	if existing.Version() >= event.Version {
		return nil
	}
	return h.store.UpsertAsync(ctx, existing)
}

type HelperVersionEventHandler struct {
	store repository.ReadModelStore[Message]
}

func (h *HelperVersionEventHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	return h.store.UpsertAsync(ctx, Message{Version: event.Version})
}

func (h *HelperVersionEventHandler) newer(event *events.DomainEvent) bool {
	return event.Version > 0
}

type InterfaceEventHandler interface {
	HandleEvent(ctx context.Context, event *events.DomainEvent) error
}

type DomainEventHandler interface {
	HandleEvent(ctx context.Context, event *events.DomainEvent) error
}

type LocalAliasEventHandler = PointerEventHandler
