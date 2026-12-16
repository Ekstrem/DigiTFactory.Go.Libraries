package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	kafkago "github.com/segmentio/kafka-go"
)

// ErrNoEventHandlers reports that a fetched event has no subscribers. Its
// offset remains uncommitted so a later subscription can handle it.
var ErrNoEventHandlers = errors.New("kafka: no event handlers")

// PoisonAction is an explicit decision for a message that could not be
// deserialized or successfully handled.
type PoisonAction int

const (
	// PoisonRetry leaves the offset uncommitted and retries the same message.
	PoisonRetry PoisonAction = iota
	// PoisonCommit explicitly acknowledges the failed message. This can lose the
	// event and therefore never happens unless a configured policy requests it.
	PoisonCommit
)

// PoisonPolicy decides how to handle a poison message. Returning an error or an
// unknown action always leaves the message uncommitted and retries it.
type PoisonPolicy interface {
	HandlePoisonMessage(context.Context, kafkago.Message, error) (PoisonAction, error)
}

// PoisonPolicyFunc adapts a function to PoisonPolicy.
type PoisonPolicyFunc func(context.Context, kafkago.Message, error) (PoisonAction, error)

// HandlePoisonMessage implements PoisonPolicy.
func (f PoisonPolicyFunc) HandlePoisonMessage(ctx context.Context, message kafkago.Message, cause error) (PoisonAction, error) {
	return f(ctx, message, cause)
}

type messageReader interface {
	FetchMessage(context.Context) (kafkago.Message, error)
	CommitMessages(context.Context, ...kafkago.Message) error
	Close() error
}

type consumerWorker struct {
	reader    messageReader
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

func (w *consumerWorker) close() error {
	w.closeOnce.Do(func() { w.closeErr = w.reader.Close() })
	return w.closeErr
}

type consumerSession struct {
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	workers map[string]*consumerWorker
}

// Consumer — Kafka consumer для доменных событий. It manually fetches and
// commits offsets, supports subscriptions while running, and can be restarted
// after Stop.
type Consumer struct {
	mu       sync.RWMutex
	handlers map[string][]events.DomainEventHandler

	options Options
	logger  *slog.Logger
	errors  chan error

	lifecycleMu   sync.Mutex
	session       *consumerSession
	readerFactory func(kafkago.ReaderConfig) messageReader
}

// NewConsumer создаёт Kafka consumer.
func NewConsumer(options Options, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	options = options.withDefaults()
	return &Consumer{
		handlers: make(map[string][]events.DomainEventHandler),
		options:  options,
		logger:   logger,
		errors:   make(chan error, 16),
		readerFactory: func(config kafkago.ReaderConfig) messageReader {
			return kafkago.NewReader(config)
		},
	}
}

// Subscribe подписывает обработчик на события ограниченного контекста. If the
// consumer is already running, a new bounded context gets its reader immediately.
func (c *Consumer) Subscribe(boundedContext string, handler events.DomainEventHandler) {
	if handler == nil {
		return
	}
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	c.mu.Lock()
	c.handlers[boundedContext] = append(c.handlers[boundedContext], handler)
	c.mu.Unlock()

	if c.session != nil && c.session.ctx.Err() == nil {
		c.startWorkerLocked(c.session, boundedContext)
	}
	c.logger.Debug("subscribed handler", "boundedContext", boundedContext)
}

// Unsubscribe отписывает обработчик от событий ограниченного контекста. The
// reader remains available so a later subscription to the same context works.
func (c *Consumer) Unsubscribe(boundedContext string, handler events.DomainEventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	handlers := c.handlers[boundedContext]
	for i, h := range handlers {
		if h == handler {
			c.handlers[boundedContext] = append(handlers[:i], handlers[i+1:]...)
			return
		}
	}
}

// StartConsuming preserves the original fire-and-report API. Use Start when the
// caller needs a synchronous configuration/context error return.
func (c *Consumer) StartConsuming(ctx context.Context) {
	if err := c.Start(ctx); err != nil {
		c.reportError(fmt.Errorf("start kafka consumer: %w", err))
	}
}

// Start starts one reader per subscribed bounded context. Repeated calls while
// running are no-ops. A canceled session can be started again after its
// goroutines and in-flight handlers have exited.
func (c *Consumer) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	c.lifecycleMu.Lock()
	for c.session != nil {
		if c.session.ctx.Err() == nil {
			c.lifecycleMu.Unlock()
			return nil
		}
		done := c.session.done
		c.lifecycleMu.Unlock()
		<-done
		c.lifecycleMu.Lock()
	}

	sessionCtx, cancel := context.WithCancel(ctx)
	session := &consumerSession{
		ctx:     sessionCtx,
		cancel:  cancel,
		done:    make(chan struct{}),
		workers: make(map[string]*consumerWorker),
	}

	c.mu.RLock()
	contexts := make([]string, 0, len(c.handlers))
	for boundedContext := range c.handlers {
		contexts = append(contexts, boundedContext)
	}
	c.mu.RUnlock()

	for _, boundedContext := range contexts {
		config, err := kafkaReaderConfig(c.options, c.topicName(boundedContext))
		if err != nil {
			cancel()
			closeErr := closeConsumerWorkers(session.workers)
			c.lifecycleMu.Unlock()
			return errors.Join(err, closeErr)
		}
		reader := c.readerFactory(config)
		session.workers[boundedContext] = &consumerWorker{reader: reader, done: make(chan struct{})}
	}

	c.session = session
	for boundedContext, worker := range session.workers {
		go c.consumeLoop(session, boundedContext, worker)
	}
	go c.finishSessionWhenCanceled(session)
	c.lifecycleMu.Unlock()
	return nil
}

// Stop preserves the original API and waits for every consumer goroutine and
// in-flight handler. Use Close to return reader-close failures synchronously.
func (c *Consumer) Stop() {
	if err := c.Close(); err != nil {
		c.reportError(err)
	}
}

// Close cancels all readers, unblocks fetches, and waits for every consumer
// goroutine and in-flight handler. It is safe to call repeatedly and concurrently.
// Reader Close failures are returned; a later Start can create a new session.
func (c *Consumer) Close() error {
	c.lifecycleMu.Lock()
	session := c.session
	if session == nil {
		c.lifecycleMu.Unlock()
		return nil
	}
	session.cancel()
	workers := make([]*consumerWorker, 0, len(session.workers))
	for _, worker := range session.workers {
		workers = append(workers, worker)
	}
	c.lifecycleMu.Unlock()

	closeErrors := make([]error, 0, len(workers))
	for _, worker := range workers {
		if err := worker.close(); err != nil {
			closeErrors = append(closeErrors, err)
		}
	}
	<-session.done

	c.lifecycleMu.Lock()
	if c.session == session {
		c.session = nil
	}
	c.lifecycleMu.Unlock()
	return errors.Join(closeErrors...)
}

// Errors exposes asynchronous fetch, processing, commit, and reader-close
// failures. The channel is not closed by Stop because the consumer can restart.
// Error delivery is non-blocking; logging remains the fallback when it is full.
func (c *Consumer) Errors() <-chan error {
	return c.errors
}

func (c *Consumer) startWorkerLocked(session *consumerSession, boundedContext string) {
	if _, exists := session.workers[boundedContext]; exists {
		return
	}
	config, err := kafkaReaderConfig(c.options, c.topicName(boundedContext))
	if err != nil {
		c.reportError(err)
		return
	}
	worker := &consumerWorker{reader: c.readerFactory(config), done: make(chan struct{})}
	session.workers[boundedContext] = worker
	go c.consumeLoop(session, boundedContext, worker)
	c.logger.Info("started kafka consumer", "topic", config.Topic)
}

func (c *Consumer) finishSessionWhenCanceled(session *consumerSession) {
	<-session.ctx.Done()

	// Subscribe holds this lock while checking session.ctx and adding a worker.
	// Once cancellation is visible and the lock is acquired, this snapshot is final.
	c.lifecycleMu.Lock()
	workers := make([]*consumerWorker, 0, len(session.workers))
	for _, worker := range session.workers {
		workers = append(workers, worker)
	}
	c.lifecycleMu.Unlock()
	for _, worker := range workers {
		<-worker.done
	}
	close(session.done)
}

func (c *Consumer) consumeLoop(session *consumerSession, boundedContext string, worker *consumerWorker) {
	defer close(worker.done)
	defer func() {
		if err := worker.close(); err != nil {
			c.reportError(fmt.Errorf("close kafka reader for %s: %w", boundedContext, err))
		}
	}()

	ctx := session.ctx
	var pending *kafkago.Message
	readyToCommit := false
	for {
		if ctx.Err() != nil {
			return
		}
		if pending == nil {
			message, err := worker.reader.FetchMessage(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				c.reportError(fmt.Errorf("fetch kafka message from %s: %w", boundedContext, err))
				if !waitConsumerRetry(ctx, c.options.RetryBackoff) {
					return
				}
				continue
			}
			pending = &message
			readyToCommit = false
		}

		var handled bool
		var err error
		if readyToCommit {
			// A prior attempt completed every handler and failed only its commit.
			// Retry the commit without invoking those handlers again.
			err = commitKafkaMessage(ctx, worker.reader, *pending)
			handled = true
		} else {
			handled, err = c.processMessage(ctx, worker.reader, boundedContext, *pending)
		}
		if handled {
			readyToCommit = true
		}
		if err == nil {
			pending = nil
			readyToCommit = false
			continue
		}
		if ctx.Err() != nil {
			return
		}

		processingErr := fmt.Errorf("process kafka message %s[%d]@%d: %w", pending.Topic, pending.Partition, pending.Offset, err)
		commitAfterPoison := false
		if !readyToCommit && c.options.PoisonPolicy != nil {
			action, policyErr := c.options.PoisonPolicy.HandlePoisonMessage(ctx, *pending, processingErr)
			if policyErr != nil {
				processingErr = errors.Join(processingErr, fmt.Errorf("poison policy: %w", policyErr))
				action = PoisonRetry
			}
			switch action {
			case PoisonRetry:
			case PoisonCommit:
				readyToCommit = true
				commitAfterPoison = true
			default:
				processingErr = errors.Join(processingErr, fmt.Errorf("poison policy returned invalid action %d; retrying without commit", action))
			}
		}
		c.reportError(processingErr)
		if commitAfterPoison {
			continue
		}
		// Whether dispatch or commit failed, never fetch a later message first:
		// committing that later offset would implicitly acknowledge this failure.
		if !waitConsumerRetry(ctx, c.options.RetryBackoff) {
			return
		}
	}
}

// processMessage deserializes and dispatches one message, then commits it only
// after every handler succeeds. The boolean reports that all handlers completed
// successfully and only a commit remains; it is true even when CommitMessages fails.
func (c *Consumer) processMessage(ctx context.Context, reader messageReader, boundedContext string, message kafkago.Message) (bool, error) {
	envelope, err := Deserialize(message.Value)
	if err != nil {
		return false, err
	}
	event, err := FromEnvelope(envelope, c.options.ValueObjectRegistry)
	if err != nil {
		return false, err
	}

	c.mu.RLock()
	handlers := append([]events.DomainEventHandler(nil), c.handlers[boundedContext]...)
	c.mu.RUnlock()
	if len(handlers) == 0 {
		return false, fmt.Errorf("%w for bounded context %q", ErrNoEventHandlers, boundedContext)
	}

	handlerErrors := make([]error, 0)
	for index, handler := range handlers {
		if err := handler.HandleEvent(ctx, event); err != nil {
			handlerErrors = append(handlerErrors, fmt.Errorf("handler %d: %w", index, err))
		}
	}
	if err := errors.Join(handlerErrors...); err != nil {
		return false, err
	}
	return true, commitKafkaMessage(ctx, reader, message)
}

func commitKafkaMessage(ctx context.Context, reader messageReader, message kafkago.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := reader.CommitMessages(ctx, message); err != nil {
		return fmt.Errorf("commit kafka message: %w", err)
	}
	return nil
}

func kafkaReaderConfig(options Options, topic string) (kafkago.ReaderConfig, error) {
	options = options.withDefaults()
	var startOffset int64
	switch strings.ToLower(strings.TrimSpace(options.AutoOffsetReset)) {
	case "earliest":
		startOffset = kafkago.FirstOffset
	case "latest":
		startOffset = kafkago.LastOffset
	default:
		return kafkago.ReaderConfig{}, fmt.Errorf("kafka: invalid AutoOffsetReset %q (want earliest or latest)", options.AutoOffsetReset)
	}
	config := kafkago.ReaderConfig{
		Brokers:          brokerAddresses(options.BootstrapServers),
		Topic:            topic,
		GroupID:          options.GroupID,
		StartOffset:      startOffset,
		CommitInterval:   0, // synchronous explicit commits only
		MaxAttempts:      options.MaxAttempts,
		MaxWait:          options.ReadTimeout,
		ReadBatchTimeout: options.ReadTimeout,
	}
	if err := config.Validate(); err != nil {
		return kafkago.ReaderConfig{}, fmt.Errorf("kafka reader configuration: %w", err)
	}
	return config, nil
}

func waitConsumerRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func closeConsumerWorkers(workers map[string]*consumerWorker) error {
	errorsList := make([]error, 0, len(workers))
	for _, worker := range workers {
		if err := worker.close(); err != nil {
			errorsList = append(errorsList, err)
		}
	}
	return errors.Join(errorsList...)
}

func (c *Consumer) reportError(err error) {
	if err == nil {
		return
	}
	c.logger.Error("kafka consumer error", "error", err)
	select {
	case c.errors <- err:
	default:
	}
}

func (c *Consumer) topicName(boundedContext string) string {
	return fmt.Sprintf("%s.%s", c.options.TopicPrefix, strings.ToLower(boundedContext))
}
