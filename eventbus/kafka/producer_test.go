package kafka

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
)

type fakeMessageWriter struct {
	mu         sync.Mutex
	messages   []kafkago.Message
	contexts   []context.Context
	writeErr   error
	closeErr   error
	closeCalls int
	started    chan struct{}
	block      chan struct{}
	startOnce  sync.Once
}

func (w *fakeMessageWriter) WriteMessages(ctx context.Context, messages ...kafkago.Message) error {
	w.mu.Lock()
	w.contexts = append(w.contexts, ctx)
	w.messages = append(w.messages, messages...)
	w.mu.Unlock()
	if w.started != nil {
		w.startOnce.Do(func() { close(w.started) })
	}
	if w.block != nil {
		<-w.block
	}
	return w.writeErr
}

func (w *fakeMessageWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closeCalls++
	return w.closeErr
}

func (w *fakeMessageWriter) snapshot() ([]kafkago.Message, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]kafkago.Message(nil), w.messages...), w.closeCalls
}

func newProducerTestEvent() *events.DomainEvent {
	return &events.DomainEvent{
		AggregateID: uuid.MustParse("11000000-0000-0000-0000-000000000001"),
		Ver:         7,
		Command: events.NewCommandToAggregate(
			uuid.MustParse("12000000-0000-0000-0000-000000000002"),
			"ChangeProfile",
			"profile-1",
			8,
		),
		BoundedContextName: "Chat.Rooms",
		ContextName:        "Chat",
		MsVersion:          12,
	}
}

func TestDefaultKafkaWriterConfiguration(t *testing.T) {
	opts := DefaultOptions()
	opts.BootstrapServers = "127.0.0.1:9092, 127.0.0.1:9093"
	writer, ok := newKafkaWriter(opts).(*kafkago.Writer)
	if !ok {
		t.Fatal("newKafkaWriter() did not return *kafka.Writer")
	}
	if writer.RequiredAcks != kafkago.RequireAll {
		t.Errorf("RequiredAcks = %v, want RequireAll", writer.RequiredAcks)
	}
	if _, ok := writer.Balancer.(*kafkago.Hash); !ok {
		t.Errorf("Balancer = %T, want *kafka.Hash", writer.Balancer)
	}
	if writer.Async {
		t.Error("Writer must be synchronous so publish errors reach the caller")
	}
	if writer.Topic != "" {
		t.Errorf("Writer.Topic = %q, want empty for a reusable cross-topic writer", writer.Topic)
	}
	if writer.MaxAttempts != 3 || writer.WriteTimeout != 10*time.Second || writer.ReadTimeout != 10*time.Second {
		t.Errorf("writer retry/timeouts = attempts %d, write %v, read %v", writer.MaxAttempts, writer.WriteTimeout, writer.ReadTimeout)
	}
	if writer.BatchTimeout <= 0 {
		t.Errorf("BatchTimeout = %v, want positive", writer.BatchTimeout)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestProducerReusesWriterAndKeysByAggregateID(t *testing.T) {
	producer := NewProducer(DefaultOptions(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	fake := &fakeMessageWriter{}
	producer.writer = fake

	first := newProducerTestEvent()
	second := newProducerTestEvent()
	second.Ver = 8
	second.Command.Ver = 9
	second.Command.CorrToken = uuid.MustParse("12000000-0000-0000-0000-000000000099")
	second.BoundedContextName = "Chat.Messages"

	if err := producer.Publish(context.Background(), first); err != nil {
		t.Fatalf("first Publish() error = %v", err)
	}
	if err := producer.Publish(context.Background(), second); err != nil {
		t.Fatalf("second Publish() error = %v", err)
	}

	messages, closeCalls := fake.snapshot()
	if len(messages) != 2 {
		t.Fatalf("WriteMessages message count = %d, want 2", len(messages))
	}
	if closeCalls != 0 {
		t.Fatalf("writer Close calls after publishes = %d, want 0", closeCalls)
	}
	for i, message := range messages {
		if got, want := string(message.Key), first.AggregateID.String(); got != want {
			t.Errorf("message %d key = %q, want aggregate ID %q", i, got, want)
		}
		if string(message.Key) == first.CorrelationToken().String() || string(message.Key) == second.CorrelationToken().String() {
			t.Errorf("message %d incorrectly uses correlation token as key", i)
		}
	}
	if messages[0].Topic != "domain-events.chat.rooms" || messages[1].Topic != "domain-events.chat.messages" {
		t.Errorf("topics = %q, %q", messages[0].Topic, messages[1].Topic)
	}
	if len(messages[0].Value) == 0 || len(messages[1].Value) == 0 {
		t.Error("published message has an empty envelope")
	}
}

func TestProducerPropagatesContextAndWriteErrors(t *testing.T) {
	producer := NewProducer(DefaultOptions(), nil)
	writeErr := errors.New("write failed")
	fake := &fakeMessageWriter{writeErr: writeErr}
	producer.writer = fake
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "propagated")

	err := producer.Publish(ctx, newProducerTestEvent())
	if !errors.Is(err, writeErr) {
		t.Fatalf("Publish() error = %v, want wrapped write error", err)
	}
	fake.mu.Lock()
	gotContext := fake.contexts[0]
	fake.mu.Unlock()
	if gotContext.Value(contextKey{}) != "propagated" {
		t.Error("Publish() did not pass the caller context to WriteMessages")
	}
}

func TestProducerCloseReturnsErrorAndRejectsLaterPublish(t *testing.T) {
	producer := NewProducer(DefaultOptions(), nil)
	closeErr := errors.New("close failed")
	fake := &fakeMessageWriter{closeErr: closeErr}
	producer.writer = fake

	if err := producer.Close(); !errors.Is(err, closeErr) {
		t.Fatalf("Close() error = %v, want close error", err)
	}
	if err := producer.Close(); err != nil {
		t.Fatalf("second Close() error = %v, want nil", err)
	}
	if err := producer.Publish(context.Background(), newProducerTestEvent()); !errors.Is(err, ErrProducerClosed) {
		t.Fatalf("Publish() after Close error = %v, want ErrProducerClosed", err)
	}
	_, closeCalls := fake.snapshot()
	if closeCalls != 1 {
		t.Fatalf("writer Close calls = %d, want 1", closeCalls)
	}
}

func TestProducerCloseWaitsForInflightWrite(t *testing.T) {
	producer := NewProducer(DefaultOptions(), nil)
	fake := &fakeMessageWriter{started: make(chan struct{}), block: make(chan struct{})}
	producer.writer = fake
	publishDone := make(chan error, 1)
	go func() { publishDone <- producer.Publish(context.Background(), newProducerTestEvent()) }()
	<-fake.started

	closeDone := make(chan error, 1)
	go func() { closeDone <- producer.Close() }()
	select {
	case err := <-closeDone:
		t.Fatalf("Close() returned before in-flight Publish completed: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(fake.block)
	if err := <-publishDone; err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if err := <-closeDone; err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}
