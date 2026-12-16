//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestConsumerIntegrationRestoresRowsAndAllowsLateSubscription(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool := newOutboxIntegrationPool(t)
	opts := DefaultOptions()
	opts.SchemaName = "consumer_integration"
	opts.TableName = "events"
	opts.PollingInterval = 10 * time.Millisecond
	opts.BatchSize = 8
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	qualified := qualifiedOutboxIntegrationName(opts)
	consumer := NewConsumer(pool, opts, discardProducerLogger())
	t.Cleanup(consumer.Stop)

	// StartConsuming owns initialization. Stop and restart must remain usable.
	if err := consumer.StartConsuming(ctx); err != nil {
		t.Fatalf("StartConsuming() initialization error = %v", err)
	}
	consumer.Stop()
	consumer.Stop()

	current := newProducerTestEvent()
	current.AggregateID = uuid.New()
	current.Command.CorrToken = uuid.New()
	producer := NewProducer(pool, opts, discardProducerLogger())
	if err := producer.Publish(ctx, current); err != nil {
		t.Fatalf("Publish() current event error = %v", err)
	}

	legacy := newProducerTestEvent()
	legacy.AggregateID = uuid.New()
	legacy.Command.CorrToken = uuid.New()
	legacy.BoundedContextName = current.BoundedContextName
	legacy.ContextName = "legacy.value.is.not.stored"
	legacy.Ver = 7
	legacy.Command.Ver = 8
	legacy.MsVersion = 99
	legacy.ResultStatus = result.Exception
	legacy.ResultReason = "legacy reason is NULL in the database"
	legacy.ChangedValueObjects = map[string]any{
		"Profile": &producerTestVO{Text: "legacy Привет 😀", Number: 9223372036854775806},
	}
	legacyEnvelope, err := NewDomainEventSerializer(opts).ToEnvelope(legacy)
	if err != nil {
		t.Fatalf("serialize legacy event: %v", err)
	}
	legacyEnvelope.CreatedAt = time.Date(2024, time.March, 4, 15, 16, 17, 0, time.UTC)
	legacyInsert := fmt.Sprintf(`INSERT INTO %s
    (bounded_context, aggregate_id, version, correlation_token,
     command_name, subject_name, command_version,
     changed_value_objects, result, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10)`, qualified)
	if _, err := pool.Exec(ctx, legacyInsert,
		legacyEnvelope.BoundedContext, legacyEnvelope.AggregateID, legacyEnvelope.Version,
		legacyEnvelope.CorrelationToken, legacyEnvelope.CommandName, legacyEnvelope.SubjectName,
		legacyEnvelope.CommandVersion, legacyEnvelope.ChangedValueObjectsJSON,
		legacyEnvelope.Result, legacyEnvelope.CreatedAt,
	); err != nil {
		t.Fatalf("insert legacy consumer row: %v", err)
	}

	// A real transactional poll without subscribers must leave both rows pending.
	if err := consumer.pollBatch(ctx); !errors.Is(err, ErrNoEventHandlers) {
		t.Fatalf("pollBatch() without handlers error = %v, want ErrNoEventHandlers", err)
	}
	if got := countProcessedConsumerIntegrationRows(t, ctx, pool, qualified); got != 0 {
		t.Fatalf("processed rows without handlers = %d, want 0", got)
	}

	if err := consumer.StartConsuming(ctx); err != nil {
		t.Fatalf("StartConsuming() restart error = %v", err)
	}
	if err := consumer.StartConsuming(ctx); err != nil {
		t.Fatalf("second StartConsuming() error = %v", err)
	}
	select {
	case err := <-consumer.Errors():
		if !errors.Is(err, ErrNoEventHandlers) {
			t.Fatalf("asynchronous poll error = %v, want ErrNoEventHandlers", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("consumer did not poll pending rows before subscription")
	}

	received := make(chan *events.DomainEvent, 4)
	consumer.Subscribe(current.BoundedContextName, consumerTestHandler(func(_ context.Context, event *events.DomainEvent) error {
		received <- event
		return nil
	}))
	gotByAggregate := make(map[uuid.UUID]*events.DomainEvent)
	for len(gotByAggregate) < 2 {
		select {
		case event := <-received:
			gotByAggregate[event.AggregateID] = event
		case <-time.After(5 * time.Second):
			t.Fatalf("late subscriber received %d distinct events, want 2", len(gotByAggregate))
		}
	}
	// Handler delivery precedes Exec and Commit. Wait for the durable state before
	// Stop cancels the polling context, rather than treating delivery as commit.
	commitDeadline := time.Now().Add(5 * time.Second)
	for countProcessedConsumerIntegrationRows(t, ctx, pool, qualified) != 2 {
		if time.Now().After(commitDeadline) {
			t.Fatal("successfully handled rows were not committed before timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
	consumer.Stop()
	consumer.Stop()

	if got := gotByAggregate[current.AggregateID]; !reflect.DeepEqual(got, current) {
		t.Errorf("current event =\n%#v\nwant complete typed event\n%#v", got, current)
	}
	legacyEnvelope.ContextName = legacy.BoundedContextName
	legacyEnvelope.MsVersion = 0
	legacyEnvelope.Reason = ""
	wantLegacy, err := NewDomainEventSerializer(opts).FromEnvelope(legacyEnvelope)
	if err != nil {
		t.Fatalf("construct expected legacy event: %v", err)
	}
	if got := gotByAggregate[legacy.AggregateID]; !reflect.DeepEqual(got, wantLegacy) {
		t.Errorf("legacy event with defaults =\n%#v\nwant\n%#v", got, wantLegacy)
	}
	if got := countProcessedConsumerIntegrationRows(t, ctx, pool, qualified); got != 2 {
		t.Errorf("processed rows after successful late subscription = %d, want 2", got)
	}
}

func TestConsumerIntegrationFailuresRemainPending(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool := newOutboxIntegrationPool(t)
	opts := DefaultOptions()
	opts.SchemaName = "consumer_failures"
	opts.TableName = "events"
	opts.BatchSize = 8
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	if err := InitializeOutbox(ctx, pool, opts, discardProducerLogger()); err != nil {
		t.Fatalf("InitializeOutbox() error = %v", err)
	}
	qualified := qualifiedOutboxIntegrationName(opts)
	producer := NewProducer(pool, opts, discardProducerLogger())

	good := newProducerTestEvent()
	good.AggregateID = uuid.New()
	handlerFailure := newProducerTestEvent()
	handlerFailure.AggregateID = uuid.New()
	deserializationFailure := newProducerTestEvent()
	deserializationFailure.AggregateID = uuid.New()
	noHandler := newProducerTestEvent()
	noHandler.AggregateID = uuid.New()
	noHandler.BoundedContextName = "Consumer.WithoutHandlers"
	for _, event := range []*events.DomainEvent{good, handlerFailure, deserializationFailure, noHandler} {
		event.Command.CorrToken = uuid.New()
		if err := producer.Publish(ctx, event); err != nil {
			t.Fatalf("Publish() fixture %s error = %v", event.AggregateID, err)
		}
	}
	unknownAlias := `[{"key":"Profile","type":"consumer.unknown.alias","payload":{}}]`
	if _, err := pool.Exec(ctx, "UPDATE "+qualified+" SET changed_value_objects = $1::jsonb WHERE aggregate_id = $2",
		unknownAlias, deserializationFailure.AggregateID); err != nil {
		t.Fatalf("install valid JSON with unknown VO alias: %v", err)
	}

	handlerErr := errors.New("integration handler failed")
	consumer := NewConsumer(pool, opts, discardProducerLogger())
	consumer.Subscribe(good.BoundedContextName, consumerTestHandler(func(_ context.Context, event *events.DomainEvent) error {
		if event.AggregateID == handlerFailure.AggregateID {
			return handlerErr
		}
		return nil
	}))
	err := consumer.pollBatch(ctx)
	for _, want := range []error{handlerErr, serialization.ErrUnknownAlias, ErrNoEventHandlers} {
		if !errors.Is(err, want) {
			t.Errorf("pollBatch() error = %v, want joined cause %v", err, want)
		}
	}
	for _, test := range []struct {
		name      string
		event     *events.DomainEvent
		processed bool
	}{
		{name: "all handlers succeeded", event: good, processed: true},
		{name: "handler failure", event: handlerFailure},
		{name: "deserialization failure", event: deserializationFailure},
		{name: "no handler", event: noHandler},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := consumerIntegrationRowProcessed(t, ctx, pool, qualified, test.event.AggregateID); got != test.processed {
				t.Errorf("processed_at set = %t, want %t", got, test.processed)
			}
		})
	}
}

func TestConsumerIntegrationConcurrentPollersDoNotDuplicateClaim(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool := newOutboxIntegrationPool(t)
	opts := DefaultOptions()
	opts.SchemaName = "consumer_concurrency"
	opts.TableName = "events"
	opts.BatchSize = 8
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	if err := InitializeOutbox(ctx, pool, opts, discardProducerLogger()); err != nil {
		t.Fatalf("InitializeOutbox() error = %v", err)
	}
	event := newProducerTestEvent()
	event.AggregateID = uuid.New()
	event.Command.CorrToken = uuid.New()
	if err := NewProducer(pool, opts, discardProducerLogger()).Publish(ctx, event); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	first := NewConsumer(pool, opts, discardProducerLogger())
	second := NewConsumer(pool, opts, discardProducerLogger())
	handlerStarted := make(chan struct{})
	releaseHandler := make(chan struct{})
	var firstCalls atomic.Int32
	var secondCalls atomic.Int32
	first.Subscribe(event.BoundedContextName, consumerTestHandler(func(context.Context, *events.DomainEvent) error {
		firstCalls.Add(1)
		close(handlerStarted)
		<-releaseHandler
		return nil
	}))
	second.Subscribe(event.BoundedContextName, consumerTestHandler(func(context.Context, *events.DomainEvent) error {
		secondCalls.Add(1)
		return nil
	}))

	firstResult := make(chan error, 1)
	go func() { firstResult <- first.pollBatch(ctx) }()
	select {
	case <-handlerStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("first poller did not enter its in-flight handler")
	}

	// The first transaction still owns the row lock while its handler is blocked.
	// SKIP LOCKED lets the second transaction finish without claiming that row.
	if err := second.pollBatch(ctx); err != nil {
		close(releaseHandler)
		<-firstResult
		t.Fatalf("second concurrent pollBatch() error = %v", err)
	}
	if got := secondCalls.Load(); got != 0 {
		close(releaseHandler)
		<-firstResult
		t.Fatalf("second poller handler calls = %d, want 0", got)
	}
	close(releaseHandler)
	if err := <-firstResult; err != nil {
		t.Fatalf("first pollBatch() error = %v", err)
	}
	if got := firstCalls.Load(); got != 1 {
		t.Errorf("first poller handler calls = %d, want 1", got)
	}
	if got := firstCalls.Load() + secondCalls.Load(); got != 1 {
		t.Errorf("total handler calls = %d, want exactly 1", got)
	}
	if processed := consumerIntegrationRowProcessed(t, ctx, pool, qualifiedOutboxIntegrationName(opts), event.AggregateID); !processed {
		t.Error("successfully claimed row does not have processed_at set")
	}
}

func countProcessedConsumerIntegrationRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, qualified string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM "+qualified+" WHERE processed_at IS NOT NULL").Scan(&count); err != nil {
		t.Fatalf("count processed consumer rows: %v", err)
	}
	return count
}

func consumerIntegrationRowProcessed(t *testing.T, ctx context.Context, pool *pgxpool.Pool, qualified string, aggregateID uuid.UUID) bool {
	t.Helper()
	var processed bool
	if err := pool.QueryRow(ctx, "SELECT processed_at IS NOT NULL FROM "+qualified+" WHERE aggregate_id = $1", aggregateID).Scan(&processed); err != nil {
		t.Fatalf("read consumer processed_at for %s: %v", aggregateID, err)
	}
	return processed
}
