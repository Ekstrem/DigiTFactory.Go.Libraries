package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Producer — INSERT доменных событий в outbox таблицу PostgreSQL.
type Producer struct {
	pool       *pgxpool.Pool
	options    Options
	names      outboxNames
	serializer *DomainEventSerializer
	logger     *slog.Logger
	configErr  error
}

// NewProducer создаёт Postgres producer.
func NewProducer(pool *pgxpool.Pool, options Options, logger *slog.Logger) *Producer {
	if logger == nil {
		logger = slog.Default()
	}
	names, err := newOutboxNames(options)
	return &Producer{
		pool:       pool,
		options:    options,
		names:      names,
		serializer: NewDomainEventSerializer(options),
		logger:     logger,
		configErr:  err,
	}
}

// Publish serializes a domain event with Options.ValueObjectRegistry and inserts
// its complete envelope into outbox. On success it guarantees only that outbox
// insert: it does not make a separate Event Store/state write atomic with outbox.
// Use PublishTx with the caller's transaction for state+outbox atomicity.
func (p *Producer) Publish(ctx context.Context, event *events.DomainEvent) error {
	if p == nil {
		return errors.New("publish outbox event: producer is nil")
	}
	if p.pool == nil {
		return errors.New("publish outbox event: pool is nil")
	}
	return p.publish(ctx, p.pool, event)
}

// PublishTx serializes a domain event with Options.ValueObjectRegistry and
// inserts its complete envelope using tx. The caller owns tx: PublishTx never
// begins, commits, or rolls it back. Using the same transaction for Event Store
// or aggregate state and this call makes those writes atomic with outbox.
func (p *Producer) PublishTx(ctx context.Context, tx pgx.Tx, event *events.DomainEvent) error {
	if tx == nil {
		return errors.New("publish outbox event: transaction is nil")
	}
	return p.publish(ctx, tx, event)
}

type outboxExecutor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func (p *Producer) publish(ctx context.Context, executor outboxExecutor, event *events.DomainEvent) error {
	if p == nil {
		return errors.New("publish outbox event: producer is nil")
	}
	if p.configErr != nil {
		return fmt.Errorf("publish outbox event configuration: %w", p.configErr)
	}
	envelope, err := p.serializer.ToEnvelope(event)
	if err != nil {
		return fmt.Errorf("serialize outbox event: %w", err)
	}

	query := fmt.Sprintf(`
INSERT INTO %s
    (bounded_context, context_name, aggregate_id, version, correlation_token,
     command_name, subject_name, command_version,
     changed_value_objects, microservice_version, result, reason, created_at)
VALUES
    ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12, $13)`,
		p.names.qualified)

	_, err = executor.Exec(ctx, query,
		envelope.BoundedContext,
		envelope.ContextName,
		envelope.AggregateID,
		envelope.Version,
		envelope.CorrelationToken,
		envelope.CommandName,
		envelope.SubjectName,
		envelope.CommandVersion,
		envelope.ChangedValueObjectsJSON,
		envelope.MsVersion,
		envelope.Result,
		envelope.Reason,
		envelope.CreatedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("insert into outbox: %w", err)
	}

	p.logger.Debug("published event to outbox",
		"schema", p.options.SchemaName,
		"table", p.options.TableName,
		"aggregateId", envelope.AggregateID,
		"contextName", envelope.ContextName,
		"microserviceVersion", envelope.MsVersion)
	return nil
}
