package events

import "context"

type DomainEvent struct {
	Version int64
}

type DomainEventHandler interface {
	HandleEvent(ctx context.Context, event *DomainEvent) error
}
