// Package inmemory предоставляет In-Memory реализацию EventBus.
// Синхронный dispatch всем подписанным хендлерам в текущем процессе.
package inmemory

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"sync"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
)

// EventBus — In-Memory реализация шины событий.
type EventBus struct {
	mu              sync.RWMutex
	handlers        map[string][]events.DomainEventHandler
	durableHandlers map[string][]events.DomainEventHandler
	logger          *slog.Logger
}

// New создаёт In-Memory шину событий.
func New(logger *slog.Logger) *EventBus {
	if logger == nil {
		logger = slog.Default()
	}

	return &EventBus{
		handlers:        make(map[string][]events.DomainEventHandler),
		durableHandlers: make(map[string][]events.DomainEventHandler),
		logger:          logger,
	}
}

// Publish публикует доменное событие синхронно всем подписчикам.
// Durable-обработчики выполняются последовательно до projection/general-подписчиков.
func (b *EventBus) Publish(ctx context.Context, event *events.DomainEvent) error {
	b.mu.RLock()
	durableSnapshot := cloneHandlers(b.durableHandlers[event.BoundedContextName])
	projectionSnapshot := cloneHandlers(b.handlers[event.BoundedContextName])
	b.mu.RUnlock()

	for _, handler := range durableSnapshot {
		if err := handler.HandleEvent(ctx, event); err != nil {
			b.logger.Error("error dispatching durable domain event",
				"handler", handlerName(handler),
				"boundedContext", event.BoundedContextName,
				"error", err)
			return fmt.Errorf("inmemory: durable handler for bounded context %q: %w", event.BoundedContextName, err)
		}
	}

	for _, handler := range projectionSnapshot {
		if err := handler.HandleEvent(ctx, event); err != nil {
			b.logger.Error("error dispatching domain event",
				"handler", handlerName(handler),
				"boundedContext", event.BoundedContextName,
				"error", err)
		}
	}
	return nil
}

// PublishAsync публикует доменное событие (в In-Memory реализации идентично Publish).
func (b *EventBus) PublishAsync(ctx context.Context, event *events.DomainEvent) error {
	return b.Publish(ctx, event)
}

// Subscribe подписывает projection/general-обработчик на события ограниченного контекста.
func (b *EventBus) Subscribe(boundedContext string, handler events.DomainEventHandler) {
	b.mu.Lock()
	b.handlers[boundedContext] = append(b.handlers[boundedContext], handler)
	b.mu.Unlock()

	b.logger.Debug("subscribed handler",
		"boundedContext", boundedContext)
}

// Unsubscribe отписывает projection/general-обработчик от событий ограниченного контекста.
func (b *EventBus) Unsubscribe(boundedContext string, handler events.DomainEventHandler) {
	if removeHandler(b.handlers, boundedContext, handler, &b.mu) {
		b.logger.Debug("unsubscribed handler",
			"boundedContext", boundedContext)
	}
}

// SubscribeDurable подписывает durable-обработчик на события ограниченного контекста.
func (b *EventBus) SubscribeDurable(boundedContext string, handler events.DomainEventHandler) {
	b.mu.Lock()
	b.durableHandlers[boundedContext] = append(b.durableHandlers[boundedContext], handler)
	b.mu.Unlock()

	b.logger.Debug("subscribed durable handler",
		"boundedContext", boundedContext)
}

// UnsubscribeDurable отписывает durable-обработчик от событий ограниченного контекста.
func (b *EventBus) UnsubscribeDurable(boundedContext string, handler events.DomainEventHandler) {
	if removeHandler(b.durableHandlers, boundedContext, handler, &b.mu) {
		b.logger.Debug("unsubscribed durable handler",
			"boundedContext", boundedContext)
	}
}

func cloneHandlers(handlers []events.DomainEventHandler) []events.DomainEventHandler {
	return append([]events.DomainEventHandler(nil), handlers...)
}

func removeHandler(
	handlersByContext map[string][]events.DomainEventHandler,
	boundedContext string,
	handler events.DomainEventHandler,
	mu *sync.RWMutex,
) bool {
	mu.Lock()
	defer mu.Unlock()

	handlers := handlersByContext[boundedContext]
	for i, candidate := range handlers {
		if sameHandler(candidate, handler) {
			handlersByContext[boundedContext] = append(handlers[:i], handlers[i+1:]...)
			return true
		}
	}
	return false
}

func sameHandler(left, right events.DomainEventHandler) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	leftValue := reflect.ValueOf(left)
	rightValue := reflect.ValueOf(right)
	if leftValue.Type() != rightValue.Type() || !leftValue.Comparable() || !rightValue.Comparable() {
		// Несравнимые значения нельзя безопасно идентифицировать через interface equality.
		return false
	}
	return left == right
}

func handlerName(h events.DomainEventHandler) string {
	return "DomainEventHandler"
}
