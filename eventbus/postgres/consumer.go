package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoEventHandlers reports that a claimed event has no subscribers for its
// bounded context. The event remains pending so a later subscription can handle it.
var ErrNoEventHandlers = errors.New("postgres: no event handlers")

type consumerDB interface {
	Begin(context.Context) (pgx.Tx, error)
}

type claimedConsumerRow struct {
	id       uuid.UUID
	envelope Envelope
}

// Consumer — polling consumer для outbox таблицы PostgreSQL.
type Consumer struct {
	mu       sync.RWMutex
	handlers map[string][]events.DomainEventHandler

	lifecycleMu sync.Mutex
	cancel      context.CancelFunc
	done        chan struct{}

	pool       *pgxpool.Pool
	db         consumerDB
	options    Options
	names      outboxNames
	configErr  error
	serializer *DomainEventSerializer
	logger     *slog.Logger
	errors     chan error

	initialize  func(context.Context) error
	pollBatchFn func(context.Context) error
}

// NewConsumer создаёт Postgres consumer.
func NewConsumer(pool *pgxpool.Pool, options Options, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	names, configErr := newOutboxNames(options)
	consumer := &Consumer{
		handlers:   make(map[string][]events.DomainEventHandler),
		pool:       pool,
		options:    options,
		names:      names,
		configErr:  configErr,
		serializer: NewDomainEventSerializer(options),
		logger:     logger,
		errors:     make(chan error, 1),
	}
	if pool != nil {
		consumer.db = pool
	}
	consumer.initialize = func(ctx context.Context) error {
		return InitializeOutbox(ctx, consumer.pool, consumer.options, consumer.logger)
	}
	consumer.pollBatchFn = consumer.pollBatch
	return consumer
}

// Subscribe подписывает обработчик на события ограниченного контекста.
func (c *Consumer) Subscribe(boundedContext string, handler events.DomainEventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.handlers[boundedContext] = append(c.handlers[boundedContext], handler)
}

// Unsubscribe отписывает обработчик.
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

// StartConsuming initializes the outbox and starts one polling goroutine.
// Repeated calls while running are no-ops. A failed initialization can be retried.
func (c *Consumer) StartConsuming(ctx context.Context) error {
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	if c.cancel != nil {
		return nil
	}

	if err := c.initialize(ctx); err != nil {
		return fmt.Errorf("initialize postgres outbox consumer: %w", err)
	}

	childCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	c.cancel = cancel
	c.done = done
	go func() {
		defer close(done)
		c.pollLoop(childCtx)
	}()
	c.logger.Info("started postgres outbox consumer")
	return nil
}

// Stop cancels polling and waits for the polling goroutine, including any
// in-flight handler, to return. Repeated calls are safe.
func (c *Consumer) Stop() {
	c.lifecycleMu.Lock()
	defer c.lifecycleMu.Unlock()
	if c.cancel == nil {
		return
	}

	c.cancel()
	if c.done != nil {
		<-c.done
	}
	c.cancel = nil
	c.done = nil
}

// Errors exposes asynchronous polling failures. The channel is not closed by
// Stop because the same Consumer can be started again.
func (c *Consumer) Errors() <-chan error {
	return c.errors
}

func (c *Consumer) pollLoop(ctx context.Context) {
	interval := c.options.PollingInterval
	if interval <= 0 {
		interval = DefaultOptions().PollingInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			if err := c.pollBatchFn(ctx); err != nil && ctx.Err() == nil {
				c.logger.Error("outbox poll error", "error", err)
				select {
				case c.errors <- err:
				default:
					// Polling must not block when nobody drains Errors.
				}
			}
		}
	}
}

func (c *Consumer) pollBatch(ctx context.Context) error {
	if c.configErr != nil {
		return fmt.Errorf("poll outbox configuration: %w", c.configErr)
	}
	if c.db == nil {
		return errors.New("poll outbox: database is nil")
	}

	tx, err := c.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin outbox poll: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	query := fmt.Sprintf(`
SELECT id, bounded_context, COALESCE(context_name, bounded_context), aggregate_id, version,
       correlation_token, command_name, subject_name, command_version,
       changed_value_objects, COALESCE(microservice_version, 0), result, COALESCE(reason, ''), created_at
FROM %s
WHERE processed_at IS NULL
ORDER BY created_at, id
LIMIT $1
FOR UPDATE SKIP LOCKED`, c.names.qualified)

	rows, err := tx.Query(ctx, query, c.options.BatchSize)
	if err != nil {
		return fmt.Errorf("claim pending outbox rows: %w", err)
	}

	claimed := make([]claimedConsumerRow, 0, c.options.BatchSize)
	for rows.Next() {
		var row claimedConsumerRow
		if err := rows.Scan(
			&row.id,
			&row.envelope.BoundedContext,
			&row.envelope.ContextName,
			&row.envelope.AggregateID,
			&row.envelope.Version,
			&row.envelope.CorrelationToken,
			&row.envelope.CommandName,
			&row.envelope.SubjectName,
			&row.envelope.CommandVersion,
			&row.envelope.ChangedValueObjectsJSON,
			&row.envelope.MsVersion,
			&row.envelope.Result,
			&row.envelope.Reason,
			&row.envelope.CreatedAt,
		); err != nil {
			rows.Close()
			return fmt.Errorf("scan claimed outbox row: %w", err)
		}
		claimed = append(claimed, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate claimed outbox rows: %w", err)
	}

	// Dispatch only after every row has been read and Rows has been closed, so
	// handler work never retains the transaction's query resources.
	processedIDs := make([]uuid.UUID, 0, len(claimed))
	dispatchErrors := make([]error, 0)
	for _, row := range claimed {
		if err := c.dispatchEnvelope(ctx, &row.envelope); err != nil {
			dispatchErrors = append(dispatchErrors, fmt.Errorf("dispatch outbox row %s: %w", row.id, err))
			continue
		}
		processedIDs = append(processedIDs, row.id)
	}
	dispatchErr := errors.Join(dispatchErrors...)

	if len(processedIDs) > 0 {
		if err := c.markProcessed(ctx, tx, processedIDs); err != nil {
			return errors.Join(dispatchErr, err)
		}
	}
	// Commit even when dispatch failed: this releases the row locks without
	// marking those failed rows as processed. Successfully handled rows in the
	// same batch are still marked and committed.
	if err := tx.Commit(ctx); err != nil {
		return errors.Join(dispatchErr, fmt.Errorf("commit outbox poll: %w", err))
	}
	return dispatchErr
}

func (c *Consumer) dispatchEnvelope(ctx context.Context, envelope *Envelope) error {
	event, err := c.serializer.FromEnvelope(envelope)
	if err != nil {
		return fmt.Errorf("deserialize outbox envelope: %w", err)
	}

	c.mu.RLock()
	snapshot := append([]events.DomainEventHandler(nil), c.handlers[envelope.BoundedContext]...)
	c.mu.RUnlock()
	if len(snapshot) == 0 {
		return fmt.Errorf("%w for bounded context %q", ErrNoEventHandlers, envelope.BoundedContext)
	}

	handlerErrors := make([]error, 0)
	for _, handler := range snapshot {
		if err := handler.HandleEvent(ctx, event); err != nil {
			handlerErrors = append(handlerErrors, fmt.Errorf("handle outbox event: %w", err))
		}
	}
	return errors.Join(handlerErrors...)
}

func (c *Consumer) markProcessed(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
	query := fmt.Sprintf(`UPDATE %s SET processed_at = NOW() WHERE id = ANY($1)`, c.names.qualified)
	if _, err := tx.Exec(ctx, query, ids); err != nil {
		return fmt.Errorf("mark outbox rows processed: %w", err)
	}
	return nil
}
