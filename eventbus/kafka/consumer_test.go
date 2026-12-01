package kafka

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
)

type kafkaTestHandler struct {
	handle func(context.Context, *events.DomainEvent) error
}

func (h *kafkaTestHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	return h.handle(ctx, event)
}

type kafkaFetchResult struct {
	message kafkago.Message
	err     error
}

type fakeMessageReader struct {
	mu           sync.Mutex
	fetch        chan kafkaFetchResult
	commits      []kafkago.Message
	commitErr    error
	commitErrors []error
	onCommit     func()
	commitSignal chan struct{}
	closeErr     error
	closeCalls   int
	fetchCalls   int
	closed       chan struct{}
	closeOnce    sync.Once
}

func newFakeMessageReader() *fakeMessageReader {
	return &fakeMessageReader{
		fetch:        make(chan kafkaFetchResult, 16),
		commitSignal: make(chan struct{}, 16),
		closed:       make(chan struct{}),
	}
}

func (r *fakeMessageReader) FetchMessage(ctx context.Context) (kafkago.Message, error) {
	r.mu.Lock()
	r.fetchCalls++
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		return kafkago.Message{}, ctx.Err()
	case <-r.closed:
		return kafkago.Message{}, io.EOF
	case result := <-r.fetch:
		return result.message, result.err
	}
}

func (r *fakeMessageReader) CommitMessages(ctx context.Context, messages ...kafkago.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	r.commits = append(r.commits, messages...)
	err := r.commitErr
	if len(r.commitErrors) > 0 {
		err = r.commitErrors[0]
		r.commitErrors = r.commitErrors[1:]
	}
	r.mu.Unlock()
	if r.onCommit != nil {
		r.onCommit()
	}
	for range messages {
		r.commitSignal <- struct{}{}
	}
	return err
}

func (r *fakeMessageReader) Close() error {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.closeCalls++
		r.mu.Unlock()
		close(r.closed)
	})
	return r.closeErr
}

func (r *fakeMessageReader) snapshot() (commits []kafkago.Message, fetchCalls, closeCalls int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]kafkago.Message(nil), r.commits...), r.fetchCalls, r.closeCalls
}

func newKafkaConsumerForTest(options Options) *Consumer {
	return NewConsumer(options, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func newKafkaConsumerTestMessage(t *testing.T) kafkago.Message {
	t.Helper()
	event := newKafkaSerializerTestEvent(result.WithWarnings)
	event.ChangedValueObjects = nil
	data, err := Serialize(event)
	if err != nil {
		t.Fatalf("Serialize() fixture error = %v", err)
	}
	return kafkago.Message{
		Topic:     "domain-events.chat.bounded",
		Partition: 2,
		Offset:    19,
		Key:       []byte(event.AggregateID.String()),
		Value:     data,
	}
}

func TestKafkaReaderConfigurationAppliesAutoOffsetReset(t *testing.T) {
	for _, test := range []struct {
		name       string
		reset      string
		wantOffset int64
	}{
		{name: "earliest", reset: "earliest", wantOffset: kafkago.FirstOffset},
		{name: "latest", reset: "latest", wantOffset: kafkago.LastOffset},
		{name: "default", reset: "", wantOffset: kafkago.FirstOffset},
		{name: "case and whitespace", reset: " LATEST ", wantOffset: kafkago.LastOffset},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := DefaultOptions()
			opts.BootstrapServers = "broker-1:9092, broker-2:9092"
			opts.AutoOffsetReset = test.reset
			config, err := kafkaReaderConfig(opts, "domain-events.chat")
			if err != nil {
				t.Fatalf("kafkaReaderConfig() error = %v", err)
			}
			if config.StartOffset != test.wantOffset {
				t.Errorf("StartOffset = %d, want %d", config.StartOffset, test.wantOffset)
			}
			if !reflect.DeepEqual(config.Brokers, []string{"broker-1:9092", "broker-2:9092"}) {
				t.Errorf("Brokers = %#v", config.Brokers)
			}
			if config.Topic != "domain-events.chat" || config.GroupID != opts.GroupID || config.CommitInterval != 0 {
				t.Errorf("reader config = %#v", config)
			}
		})
	}

	opts := DefaultOptions()
	opts.AutoOffsetReset = "middle"
	if _, err := kafkaReaderConfig(opts, "domain-events.chat"); err == nil {
		t.Fatal("kafkaReaderConfig() with invalid AutoOffsetReset error = nil")
	}
}

func TestConsumerCommitsOnlyAfterEveryHandlerSucceeds(t *testing.T) {
	message := newKafkaConsumerTestMessage(t)
	for _, test := range []struct {
		name         string
		firstErr     error
		secondErr    error
		commitErr    error
		wantCommit   int
		wantHandled  bool
		wantError    error
		wantEventLog []string
	}{
		{name: "all succeed", wantCommit: 1, wantHandled: true, wantEventLog: []string{"first", "second", "commit"}},
		{name: "first fails", firstErr: errors.New("first failed"), wantHandled: false, wantError: errors.New("first failed"), wantEventLog: []string{"first", "second"}},
		{name: "second fails", secondErr: errors.New("second failed"), wantHandled: false, wantError: errors.New("second failed"), wantEventLog: []string{"first", "second"}},
		{name: "commit fails", commitErr: errors.New("commit failed"), wantCommit: 1, wantHandled: true, wantError: errors.New("commit failed"), wantEventLog: []string{"first", "second", "commit"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			consumer := newKafkaConsumerForTest(DefaultOptions())
			reader := newFakeMessageReader()
			reader.commitErr = test.commitErr
			eventLog := []string{}
			reader.onCommit = func() { eventLog = append(eventLog, "commit") }
			var firstEvent, secondEvent *events.DomainEvent
			consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(_ context.Context, event *events.DomainEvent) error {
				eventLog = append(eventLog, "first")
				firstEvent = event
				return test.firstErr
			}})
			consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(_ context.Context, event *events.DomainEvent) error {
				eventLog = append(eventLog, "second")
				secondEvent = event
				return test.secondErr
			}})

			handled, err := consumer.processMessage(context.Background(), reader, "Chat.Bounded", message)
			if test.wantError == nil && err != nil {
				t.Fatalf("processMessage() error = %v", err)
			}
			if test.wantError != nil && (err == nil || err.Error() == "" || !containsErrorText(err, test.wantError.Error())) {
				t.Fatalf("processMessage() error = %v, want error containing %q", err, test.wantError)
			}
			if handled != test.wantHandled {
				t.Errorf("handled = %v, want %v", handled, test.wantHandled)
			}
			commits, _, _ := reader.snapshot()
			if len(commits) != test.wantCommit {
				t.Errorf("CommitMessages calls = %d, want %d", len(commits), test.wantCommit)
			}
			if !reflect.DeepEqual(eventLog, test.wantEventLog) {
				t.Errorf("event order = %#v, want %#v", eventLog, test.wantEventLog)
			}
			if firstEvent == nil || secondEvent == nil {
				t.Fatal("not every handler received the event")
			}
			if firstEvent != secondEvent {
				t.Error("handlers did not receive the same immutable event snapshot")
			}
			if firstEvent.Ver != 41 || firstEvent.Command.Ver != 1042 || firstEvent.MsVersion != 17 || firstEvent.ResultStatus != result.WithWarnings || firstEvent.ContextName != "Chat" {
				t.Errorf("dispatched event lost envelope fields: %#v", firstEvent)
			}
		})
	}
}

func containsErrorText(err error, text string) bool {
	return err != nil && len(text) > 0 && strings.Contains(err.Error(), text)
}

func TestConsumerDoesNotCommitDeserializeOrNoHandlerFailures(t *testing.T) {
	t.Run("deserialize", func(t *testing.T) {
		consumer := newKafkaConsumerForTest(DefaultOptions())
		reader := newFakeMessageReader()
		handled, err := consumer.processMessage(context.Background(), reader, "Chat.Bounded", kafkago.Message{Value: []byte(`{"broken":`)})
		if err == nil || handled {
			t.Fatalf("processMessage() = handled %v, error %v; want false and deserialize error", handled, err)
		}
		commits, _, _ := reader.snapshot()
		if len(commits) != 0 {
			t.Fatalf("commits = %d, want 0", len(commits))
		}
	})

	t.Run("no handler", func(t *testing.T) {
		consumer := newKafkaConsumerForTest(DefaultOptions())
		reader := newFakeMessageReader()
		handled, err := consumer.processMessage(context.Background(), reader, "Chat.Bounded", newKafkaConsumerTestMessage(t))
		if !errors.Is(err, ErrNoEventHandlers) || handled {
			t.Fatalf("processMessage() = handled %v, error %v; want false and ErrNoEventHandlers", handled, err)
		}
		commits, _, _ := reader.snapshot()
		if len(commits) != 0 {
			t.Fatalf("commits = %d, want 0", len(commits))
		}
	})
}

func TestConsumerPropagatesContextToHandlers(t *testing.T) {
	consumer := newKafkaConsumerForTest(DefaultOptions())
	reader := newFakeMessageReader()
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "caller-context")
	called := false
	consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(got context.Context, _ *events.DomainEvent) error {
		called = true
		if got.Value(contextKey{}) != "caller-context" {
			t.Error("handler did not receive caller context")
		}
		return nil
	}})
	if _, err := consumer.processMessage(ctx, reader, "Chat.Bounded", newKafkaConsumerTestMessage(t)); err != nil {
		t.Fatalf("processMessage() error = %v", err)
	}
	if !called {
		t.Fatal("handler was not called")
	}
}

func TestConsumerLateSubscriptionStartsWorker(t *testing.T) {
	consumer := newKafkaConsumerForTest(DefaultOptions())
	var mu sync.Mutex
	var readers []*fakeMessageReader
	consumer.readerFactory = func(kafkago.ReaderConfig) messageReader {
		reader := newFakeMessageReader()
		mu.Lock()
		readers = append(readers, reader)
		mu.Unlock()
		return reader
	}
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("StartConsuming() error = %v", err)
	}
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("idempotent StartConsuming() error = %v", err)
	}
	consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error { return nil }})
	consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error { return nil }})
	mu.Lock()
	readerCount := len(readers)
	mu.Unlock()
	if readerCount != 1 {
		t.Fatalf("reader count after late subscriptions = %d, want 1", readerCount)
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("idempotent Stop() error = %v", err)
	}

	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("restart StartConsuming() error = %v", err)
	}
	mu.Lock()
	readerCount = len(readers)
	mu.Unlock()
	if readerCount != 2 {
		t.Fatalf("reader count after restart = %d, want 2", readerCount)
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("final Stop() error = %v", err)
	}
}

func TestConsumerStopWaitsForInflightHandler(t *testing.T) {
	opts := DefaultOptions()
	consumer := newKafkaConsumerForTest(opts)
	reader := newFakeMessageReader()
	reader.fetch <- kafkaFetchResult{message: newKafkaConsumerTestMessage(t)}
	consumer.readerFactory = func(kafkago.ReaderConfig) messageReader { return reader }
	entered := make(chan struct{})
	release := make(chan struct{})
	consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error {
		close(entered)
		<-release
		return nil
	}})
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("StartConsuming() error = %v", err)
	}
	<-entered
	stopDone := make(chan error, 1)
	go func() { stopDone <- consumer.Close() }()
	select {
	case err := <-stopDone:
		t.Fatalf("Stop() returned before handler completed: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	if err := <-stopDone; err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	_, _, closeCalls := reader.snapshot()
	if closeCalls != 1 {
		t.Fatalf("reader Close calls = %d, want 1", closeCalls)
	}
}

func TestConsumerReturnsReaderCloseErrors(t *testing.T) {
	consumer := newKafkaConsumerForTest(DefaultOptions())
	closeErr := errors.New("reader close failed")
	reader := newFakeMessageReader()
	reader.closeErr = closeErr
	consumer.readerFactory = func(kafkago.ReaderConfig) messageReader { return reader }
	consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error { return nil }})
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("StartConsuming() error = %v", err)
	}
	if err := consumer.Close(); !errors.Is(err, closeErr) {
		t.Fatalf("Stop() error = %v, want reader close error", err)
	}
}

func TestConsumerPoisonDefaultDoesNotAckAndExplicitPolicyCanAck(t *testing.T) {
	for _, test := range []struct {
		name        string
		policy      PoisonPolicy
		wantCommits int
	}{
		{name: "default retry", wantCommits: 0},
		{name: "explicit commit", policy: PoisonPolicyFunc(func(context.Context, kafkago.Message, error) (PoisonAction, error) { return PoisonCommit, nil }), wantCommits: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := DefaultOptions()
			opts.RetryBackoff = time.Hour
			opts.PoisonPolicy = test.policy
			consumer := newKafkaConsumerForTest(opts)
			reader := newFakeMessageReader()
			reader.fetch <- kafkaFetchResult{message: kafkago.Message{Value: []byte(`not-json`)}}
			consumer.readerFactory = func(kafkago.ReaderConfig) messageReader { return reader }
			consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error { return nil }})
			if err := consumer.Start(context.Background()); err != nil {
				t.Fatalf("StartConsuming() error = %v", err)
			}
			select {
			case err := <-consumer.Errors():
				if err == nil {
					t.Fatal("Errors() returned nil")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for poison error")
			}
			if test.wantCommits > 0 {
				select {
				case <-reader.commitSignal:
				case <-time.After(2 * time.Second):
					t.Fatal("timed out waiting for explicit poison commit")
				}
			}
			if err := consumer.Close(); err != nil {
				t.Fatalf("Stop() error = %v", err)
			}
			commits, fetchCalls, _ := reader.snapshot()
			if len(commits) != test.wantCommits {
				t.Errorf("commits = %d, want %d", len(commits), test.wantCommits)
			}
			if test.wantCommits == 0 && fetchCalls != 1 {
				t.Errorf("FetchMessage calls = %d, want 1 while failed message remains pending", fetchCalls)
			}
		})
	}
}

func TestConsumerCommitFailureRetriesCommitWithoutRerunningHandlers(t *testing.T) {
	opts := DefaultOptions()
	opts.RetryBackoff = time.Millisecond
	consumer := newKafkaConsumerForTest(opts)
	reader := newFakeMessageReader()
	reader.commitErrors = []error{errors.New("temporary commit failure"), nil}
	reader.fetch <- kafkaFetchResult{message: newKafkaConsumerTestMessage(t)}
	consumer.readerFactory = func(kafkago.ReaderConfig) messageReader { return reader }
	handlerCalls := 0
	consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error {
		handlerCalls++
		return nil
	}})
	if err := consumer.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	select {
	case <-reader.commitSignal:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial commit")
	}
	select {
	case err := <-consumer.Errors():
		if err == nil || !strings.Contains(err.Error(), "temporary commit failure") {
			t.Fatalf("commit error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for commit error")
	}
	_, fetchesAfterFailure, _ := reader.snapshot()
	if fetchesAfterFailure != 1 {
		t.Fatalf("FetchMessage calls after commit failure = %d, want 1", fetchesAfterFailure)
	}
	select {
	case <-reader.commitSignal:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for commit retry")
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	commits, _, _ := reader.snapshot()
	if handlerCalls != 1 {
		t.Errorf("handler calls = %d, want 1 after commit-only retry", handlerCalls)
	}
	if len(commits) != 2 {
		t.Errorf("commit attempts = %d, want 2", len(commits))
	}
}

func TestConsumerConcurrentStartIsIdempotent(t *testing.T) {
	consumer := newKafkaConsumerForTest(DefaultOptions())
	var mu sync.Mutex
	readerCount := 0
	consumer.readerFactory = func(kafkago.ReaderConfig) messageReader {
		mu.Lock()
		readerCount++
		mu.Unlock()
		return newFakeMessageReader()
	}
	consumer.Subscribe("Chat.Bounded", &kafkaTestHandler{handle: func(context.Context, *events.DomainEvent) error { return nil }})
	const goroutines = 16
	errorsCh := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errorsCh <- consumer.Start(context.Background())
		}()
	}
	wg.Wait()
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatalf("concurrent StartConsuming() error = %v", err)
		}
	}
	mu.Lock()
	gotReaders := readerCount
	mu.Unlock()
	if gotReaders != 1 {
		t.Fatalf("reader count = %d, want 1", gotReaders)
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
}

func TestConsumerMessageMetadataIsNotUsedAsAggregateIdentity(t *testing.T) {
	// Keep a direct correlation-token regression beside dispatch tests: ordering
	// identity comes only from DomainEvent.AggregateID, never message metadata.
	message := newKafkaConsumerTestMessage(t)
	envelope, err := Deserialize(message.Value)
	if err != nil {
		t.Fatal(err)
	}
	if envelope.AggregateID == uuid.Nil || envelope.AggregateID == envelope.CorrelationToken {
		t.Fatal("invalid fixture: aggregate identity must differ from correlation token")
	}
}
