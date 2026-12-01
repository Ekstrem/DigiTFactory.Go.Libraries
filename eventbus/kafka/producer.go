package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	kafkago "github.com/segmentio/kafka-go"
)

// ErrProducerClosed reports an attempt to publish after Producer.Close.
var ErrProducerClosed = errors.New("kafka: producer is closed")

type messageWriter interface {
	WriteMessages(context.Context, ...kafkago.Message) error
	Close() error
}

// Producer — Kafka producer для доменных событий. A single synchronous writer
// is reused for every topic until Close.
type Producer struct {
	options Options
	logger  *slog.Logger

	mu     sync.RWMutex
	writer messageWriter
	closed bool
}

// NewProducer создаёт Kafka producer.
func NewProducer(options Options, logger *slog.Logger) *Producer {
	if logger == nil {
		logger = slog.Default()
	}
	options = options.withDefaults()
	return &Producer{
		options: options,
		logger:  logger,
		writer:  newKafkaWriter(options),
	}
}

func newKafkaWriter(options Options) messageWriter {
	options = options.withDefaults()
	return &kafkago.Writer{
		Addr:         kafkago.TCP(brokerAddresses(options.BootstrapServers)...),
		Balancer:     &kafkago.Hash{},
		RequiredAcks: kafkago.RequireAll,
		MaxAttempts:  options.MaxAttempts,
		WriteTimeout: options.WriteTimeout,
		ReadTimeout:  options.ReadTimeout,
		BatchTimeout: options.BatchTimeout,
		Async:        false,
	}
}

// Publish публикует доменное событие в Kafka. AggregateID is always the
// partition key, so correlation tokens cannot reorder an aggregate's events.
func (p *Producer) Publish(ctx context.Context, event *events.DomainEvent) error {
	if p == nil {
		return errors.New("publish to kafka: producer is nil")
	}
	data, err := SerializeWithRegistry(event, p.options.ValueObjectRegistry)
	if err != nil {
		return fmt.Errorf("serialize event: %w", err)
	}
	topic := p.topicName(event.BoundedContextName)
	message := kafkago.Message{
		Topic: topic,
		Key:   []byte(event.AggregateID.String()),
		Value: data,
	}

	// Read locks allow concurrent Writer.WriteMessages calls (supported by
	// kafka-go) while excluding Close until every in-flight publish returns.
	p.mu.RLock()
	if p.closed || p.writer == nil {
		p.mu.RUnlock()
		return ErrProducerClosed
	}
	err = p.writer.WriteMessages(ctx, message)
	p.mu.RUnlock()
	if err != nil {
		return fmt.Errorf("publish to kafka topic %s: %w", topic, err)
	}

	p.logger.Debug("published event to kafka",
		"topic", topic,
		"aggregateId", event.AggregateID)
	return nil
}

// PublishAsync retains the EventBus API's name while preserving synchronous
// error delivery: Kafka acknowledgements and WriteMessages errors are returned.
func (p *Producer) PublishAsync(ctx context.Context, event *events.DomainEvent) error {
	return p.Publish(ctx, event)
}

// Close flushes and closes the persistent writer. It waits for in-flight
// Publish calls and returns the writer's close error. Repeated calls are no-ops.
func (p *Producer) Close() error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	if p.writer == nil {
		return nil
	}
	if err := p.writer.Close(); err != nil {
		return fmt.Errorf("close kafka producer: %w", err)
	}
	p.writer = nil
	return nil
}

func (p *Producer) topicName(boundedContext string) string {
	return fmt.Sprintf("%s.%s", p.options.TopicPrefix, strings.ToLower(boundedContext))
}

func brokerAddresses(bootstrapServers string) []string {
	parts := strings.Split(bootstrapServers, ",")
	addresses := make([]string, 0, len(parts))
	for _, part := range parts {
		if address := strings.TrimSpace(part); address != "" {
			addresses = append(addresses, address)
		}
	}
	return addresses
}
