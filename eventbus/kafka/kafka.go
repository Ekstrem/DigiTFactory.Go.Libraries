package kafka

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
)

// EventBus — Kafka реализация шины событий.
// Композиция Producer и Consumer.
type EventBus struct {
	producer *Producer
	consumer *Consumer
}

// New создаёт Kafka шину событий.
func New(options Options, logger *slog.Logger) *EventBus {
	return &EventBus{
		producer: NewProducer(options, logger),
		consumer: NewConsumer(options, logger),
	}
}

// Publish публикует доменное событие через Kafka producer.
func (b *EventBus) Publish(ctx context.Context, event *events.DomainEvent) error {
	return b.producer.Publish(ctx, event)
}

// PublishAsync публикует доменное событие через Kafka producer.
func (b *EventBus) PublishAsync(ctx context.Context, event *events.DomainEvent) error {
	return b.producer.Publish(ctx, event)
}

// Subscribe подписывает обработчик на события ограниченного контекста.
func (b *EventBus) Subscribe(boundedContext string, handler events.DomainEventHandler) {
	b.consumer.Subscribe(boundedContext, handler)
}

// Unsubscribe отписывает обработчик от событий ограниченного контекста.
func (b *EventBus) Unsubscribe(boundedContext string, handler events.DomainEventHandler) {
	b.consumer.Unsubscribe(boundedContext, handler)
}

// StartConsuming запускает background consumer goroutines and preserves the
// original no-result API. Use Start for synchronous lifecycle errors.
func (b *EventBus) StartConsuming(ctx context.Context) {
	b.consumer.StartConsuming(ctx)
}

// Start is the checked lifecycle alternative to StartConsuming.
func (b *EventBus) Start(ctx context.Context) error {
	return b.consumer.Start(ctx)
}

// Stop останавливает все consumer goroutines and waits for in-flight handlers.
// Reader-close failures are reported through Errors; Close also returns them.
func (b *EventBus) Stop() {
	b.consumer.Stop()
}

// Errors exposes asynchronous consumer failures.
func (b *EventBus) Errors() <-chan error {
	return b.consumer.Errors()
}

// Close stops consumers and closes the persistent producer writer, returning
// both kinds of close failure. The producer cannot be reused after Close.
func (b *EventBus) Close() error {
	return errors.Join(b.consumer.Close(), b.producer.Close())
}
