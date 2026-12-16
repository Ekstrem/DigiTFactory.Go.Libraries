//go:build integration

package kafka

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
)

func TestKafkaIntegrationTypedProduceConsumeLateSubscribeAndAggregateOrdering(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	opts, client := newKafkaIntegrationFixture(t, ctx, 3)
	topic := opts.TopicPrefix + ".integration"
	producer := NewProducer(opts, kafkaIntegrationLogger())
	consumer := NewConsumer(opts, kafkaIntegrationLogger())
	t.Cleanup(func() {
		if err := consumer.Close(); err != nil {
			t.Errorf("consumer Stop() cleanup error = %v", err)
		}
		if err := producer.Close(); err != nil {
			t.Errorf("producer Close() cleanup error = %v", err)
		}
	})

	// Start with no subscriptions. Events published before the late subscription
	// must still be read from earliest and retain their complete typed envelope.
	if err := consumer.Start(ctx); err != nil {
		t.Fatalf("StartConsuming() error = %v", err)
	}
	aggregateID := uuid.New()
	expected := make([]*events.DomainEvent, 3)
	for i := range expected {
		event := newKafkaSerializerTestEvent(result.DomainOperationResult(i))
		event.AggregateID = aggregateID
		event.Ver = int64(40 + i)
		event.Command.Ver = int64(1040 + i)
		event.Command.CorrToken = uuid.New()
		event.BoundedContextName = "Integration"
		event.ChangedValueObjects = map[string]any{
			"Profile": &kafkaSerializerTestVO{Text: fmt.Sprintf("typed-%d- Привет 😀", i), Number: int64(1000 + i)},
		}
		expected[i] = event
		if err := producer.Publish(ctx, event); err != nil {
			t.Fatalf("Publish() event %d error = %v", i, err)
		}
	}

	received := make(chan *events.DomainEvent, len(expected))
	consumer.Subscribe("Integration", &kafkaTestHandler{handle: func(_ context.Context, event *events.DomainEvent) error {
		received <- event
		return nil
	}})
	for i, want := range expected {
		select {
		case got := <-received:
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("event %d =\n%#v\nwant complete typed event\n%#v", i, got, want)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("timed out waiting for event %d", i)
		}
	}
	if err := consumer.Start(ctx); err != nil {
		t.Fatalf("idempotent StartConsuming() error = %v", err)
	}

	offsets := waitForKafkaIntegrationCommits(t, ctx, client, opts.GroupID, topic, 3, len(expected))
	committedPartition := -1
	for partition, offset := range offsets {
		if offset < 0 {
			continue
		}
		if offset != int64(len(expected)) {
			t.Fatalf("partition %d committed offset = %d, want %d", partition, offset, len(expected))
		}
		if committedPartition != -1 {
			t.Fatalf("same aggregate key was distributed across partitions %d and %d", committedPartition, partition)
		}
		committedPartition = partition
	}
	if committedPartition == -1 {
		t.Fatal("no partition has the expected committed aggregate stream")
	}
}

func TestKafkaIntegrationHandlerFailureIsNotCommittedAndRedeliversAfterRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	opts, client := newKafkaIntegrationFixture(t, ctx, 1)
	opts.RetryBackoff = time.Hour // restart, rather than a fast retry, drives redelivery
	topic := opts.TopicPrefix + ".integration"
	producer := NewProducer(opts, kafkaIntegrationLogger())
	consumer := NewConsumer(opts, kafkaIntegrationLogger())
	t.Cleanup(func() {
		if err := consumer.Close(); err != nil {
			t.Errorf("consumer Stop() cleanup error = %v", err)
		}
		if err := producer.Close(); err != nil {
			t.Errorf("producer Close() cleanup error = %v", err)
		}
	})

	aggregateID := uuid.New()
	for version := int64(1); version <= 2; version++ {
		event := newKafkaSerializerTestEvent(result.Success)
		event.AggregateID = aggregateID
		event.Ver = version
		event.Command.Ver = version + 1
		event.Command.CorrToken = uuid.New()
		event.BoundedContextName = "Integration"
		event.ChangedValueObjects = nil
		if err := producer.Publish(ctx, event); err != nil {
			t.Fatalf("Publish() version %d error = %v", version, err)
		}
	}

	handlerErr := errors.New("integration handler failure")
	attempted := make(chan struct{}, 1)
	failing := &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error {
		attempted <- struct{}{}
		return handlerErr
	}}
	consumer.Subscribe("Integration", failing)
	if err := consumer.Start(ctx); err != nil {
		t.Fatalf("StartConsuming() error = %v", err)
	}
	select {
	case <-attempted:
	case <-time.After(20 * time.Second):
		t.Fatal("failing handler was not invoked")
	}
	select {
	case err := <-consumer.Errors():
		if !errors.Is(err, handlerErr) {
			t.Fatalf("consumer error = %v, want wrapped handler error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler failure was not surfaced through Errors")
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("Stop() after handler failure error = %v", err)
	}
	offsets := waitForKafkaIntegrationCommits(t, ctx, client, opts.GroupID, topic, 1, 0)
	if offsets[0] >= 0 {
		t.Fatalf("failed message has committed offset %d, want no committed offset", offsets[0])
	}

	consumer.Unsubscribe("Integration", failing)
	received := make(chan *events.DomainEvent, 2)
	consumer.Subscribe("Integration", &kafkaTestHandler{handle: func(_ context.Context, event *events.DomainEvent) error {
		received <- event
		return nil
	}})
	if err := consumer.Start(ctx); err != nil {
		t.Fatalf("restart StartConsuming() error = %v", err)
	}
	for wantVersion := int64(1); wantVersion <= 2; wantVersion++ {
		select {
		case event := <-received:
			if event.AggregateID != aggregateID || event.Ver != wantVersion {
				t.Fatalf("redelivered event = aggregate %s version %d, want aggregate %s version %d", event.AggregateID, event.Ver, aggregateID, wantVersion)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("timed out waiting for redelivered version %d", wantVersion)
		}
	}
	waitForKafkaIntegrationCommits(t, ctx, client, opts.GroupID, topic, 1, 2)
	if err := consumer.Close(); err != nil {
		t.Fatalf("Stop() after restart error = %v", err)
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("idempotent Stop() error = %v", err)
	}
}

func newKafkaIntegrationFixture(t *testing.T, ctx context.Context, partitions int) (Options, *kafkago.Client) {
	t.Helper()
	setting := strings.TrimSpace(os.Getenv("DTF_TEST_KAFKA"))
	if setting == "" {
		t.Fatal("DTF_TEST_KAFKA is required for Kafka integration tests; set it to a broker address (or 1 for 127.0.0.1:9092); refusing to skip a required integration job")
	}
	if setting == "1" || strings.EqualFold(setting, "true") {
		setting = "127.0.0.1:9092"
	}
	brokers := brokerAddresses(setting)
	if len(brokers) == 0 {
		t.Fatal("DTF_TEST_KAFKA contains no broker address")
	}
	client := &kafkago.Client{Addr: kafkago.TCP(brokers...), Timeout: 10 * time.Second}
	unique := strings.ReplaceAll(uuid.NewString(), "-", "")
	opts := DefaultOptions()
	opts.BootstrapServers = setting
	opts.TopicPrefix = "dtf-go-it-" + unique
	opts.GroupID = "dtf-go-group-" + unique
	opts.AutoOffsetReset = "earliest"
	opts.ValueObjectRegistry = newKafkaSerializerTestRegistry(t)
	opts.MaxAttempts = 5
	opts.WriteTimeout = 10 * time.Second
	opts.ReadTimeout = 10 * time.Second
	opts.BatchTimeout = 5 * time.Millisecond
	opts.RetryBackoff = 25 * time.Millisecond
	topic := opts.TopicPrefix + ".integration"
	response, err := client.CreateTopics(ctx, &kafkago.CreateTopicsRequest{Topics: []kafkago.TopicConfig{{
		Topic:             topic,
		NumPartitions:     partitions,
		ReplicationFactor: 1,
	}}})
	if err != nil {
		t.Fatalf("CreateTopics() error = %v", err)
	}
	if err := response.Errors[topic]; err != nil {
		t.Fatalf("CreateTopics(%s) error = %v", topic, err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		response, err := client.DeleteTopics(cleanupCtx, &kafkago.DeleteTopicsRequest{Topics: []string{topic}})
		if err != nil {
			t.Errorf("DeleteTopics() cleanup error = %v", err)
			return
		}
		if err := response.Errors[topic]; err != nil {
			t.Errorf("DeleteTopics(%s) cleanup error = %v", topic, err)
		}
	})
	return opts, client
}

func waitForKafkaIntegrationCommits(
	t *testing.T,
	ctx context.Context,
	client *kafkago.Client,
	groupID string,
	topic string,
	partitions int,
	wantTotal int,
) map[int]int64 {
	t.Helper()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		offsets, err := kafkaIntegrationOffsets(ctx, client, groupID, topic, partitions)
		if err == nil {
			total := int64(0)
			for _, offset := range offsets {
				if offset > 0 {
					total += offset
				}
			}
			if total == int64(wantTotal) {
				return offsets
			}
			lastErr = fmt.Errorf("committed offset total = %d, want %d (offsets %#v)", total, wantTotal, offsets)
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			t.Fatalf("waiting for committed offsets: %v; last result: %v", ctx.Err(), lastErr)
		case <-ticker.C:
		}
	}
}

func kafkaIntegrationOffsets(ctx context.Context, client *kafkago.Client, groupID, topic string, partitions int) (map[int]int64, error) {
	partitionIDs := make([]int, partitions)
	for i := range partitionIDs {
		partitionIDs[i] = i
	}
	response, err := client.OffsetFetch(ctx, &kafkago.OffsetFetchRequest{
		GroupID: groupID,
		Topics:  map[string][]int{topic: partitionIDs},
	})
	if err != nil {
		return nil, err
	}
	if response.Error != nil {
		return nil, response.Error
	}
	offsets := make(map[int]int64, partitions)
	for _, partition := range response.Topics[topic] {
		if partition.Error != nil {
			return nil, partition.Error
		}
		offsets[partition.Partition] = partition.CommittedOffset
	}
	if len(offsets) != partitions {
		return nil, fmt.Errorf("OffsetFetch returned %d partitions, want %d", len(offsets), partitions)
	}
	return offsets, nil
}

func kafkaIntegrationLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
