package postgres

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const producerTestVOAlias = "test.outbox.profile"

type producerTestVO struct {
	Text   string `json:"text"`
	Number int64  `json:"number"`
}

type unregisteredProducerTestVO struct {
	Text string `json:"text"`
}

func newProducerTestRegistry(t *testing.T) *serialization.Registry {
	t.Helper()
	registry := serialization.NewRegistry()
	if err := registry.Register(producerTestVOAlias, func() any { return &producerTestVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return registry
}

func newProducerTestEvent() *events.DomainEvent {
	return &events.DomainEvent{
		AggregateID: uuid.MustParse("11000000-0000-0000-0000-000000000001"),
		Ver:         41,
		Command: &events.CommandToAggregateData{
			CorrToken: uuid.MustParse("22000000-0000-0000-0000-000000000002"),
			Ver:       1042,
			CmdName:   "ИзменитьПрофиль",
			SubjName:  "user-😀",
		},
		ChangedValueObjects: map[string]any{
			"Profile": &producerTestVO{
				Text:   "Žluťoučký Привет 中文 😀",
				Number: 9223372036854775807,
			},
		},
		BoundedContextName: "Chat.Bounded",
		ContextName:        "Chat.Context",
		MsVersion:          17,
		ResultStatus:       result.WithWarnings,
		ResultReason:       "предупреждение ⚠️",
	}
}

func discardProducerLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type recordingProducerTx struct {
	pgx.Tx
	query         string
	args          []any
	execCalls     int
	commitCalls   int
	rollbackCalls int
	execErr       error
}

func (tx *recordingProducerTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	tx.execCalls++
	tx.query = query
	tx.args = append([]any(nil), args...)
	if tx.execErr != nil {
		return pgconn.CommandTag{}, tx.execErr
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (tx *recordingProducerTx) Commit(context.Context) error {
	tx.commitCalls++
	return nil
}

func (tx *recordingProducerTx) Rollback(context.Context) error {
	tx.rollbackCalls++
	return nil
}

func TestProducerPublishTxUsesTypedSerializerAndCompleteEnvelope(t *testing.T) {
	registry := newProducerTestRegistry(t)
	opts := DefaultOptions()
	opts.SchemaName = "outbox_test"
	opts.TableName = "events"
	opts.ValueObjectRegistry = registry
	producer := NewProducer(nil, opts, discardProducerLogger())
	tx := &recordingProducerTx{}
	event := newProducerTestEvent()

	if err := producer.PublishTx(context.Background(), tx, event); err != nil {
		t.Fatalf("PublishTx() error = %v", err)
	}
	if tx.execCalls != 1 {
		t.Fatalf("Exec() calls = %d, want 1", tx.execCalls)
	}
	if tx.commitCalls != 0 || tx.rollbackCalls != 0 {
		t.Fatalf("PublishTx() controlled caller transaction: Commit=%d Rollback=%d", tx.commitCalls, tx.rollbackCalls)
	}

	query := strings.Join(strings.Fields(tx.query), " ")
	for _, fragment := range []string{
		`INSERT INTO "outbox_test"."events"`,
		`bounded_context, context_name, aggregate_id, version, correlation_token,`,
		`command_name, subject_name, command_version,`,
		`changed_value_objects, microservice_version, result, reason, created_at`,
		`$9::jsonb`,
		`$13`,
	} {
		if !strings.Contains(query, fragment) {
			t.Errorf("PublishTx() query %q does not contain %q", query, fragment)
		}
	}

	if len(tx.args) != 13 {
		t.Fatalf("Exec() argument count = %d, want 13: %#v", len(tx.args), tx.args)
	}
	want := []any{
		event.BoundedContextName,
		event.ContextName,
		event.AggregateID,
		event.Ver,
		event.Command.CorrToken,
		event.Command.CmdName,
		event.Command.SubjName,
		event.Command.Ver,
		`[{"key":"Profile","type":"test.outbox.profile","payload":{"text":"Žluťoučký Привет 中文 😀","number":9223372036854775807}}]`,
		event.MsVersion,
		event.ResultStatus.String(),
		event.ResultReason,
	}
	if !reflect.DeepEqual(tx.args[:12], want) {
		t.Errorf("Exec() arguments =\n%#v\nwant\n%#v", tx.args[:12], want)
	}
	createdAt, ok := tx.args[12].(time.Time)
	if !ok {
		t.Fatalf("created_at argument type = %T, want time.Time", tx.args[12])
	}
	if createdAt.IsZero() || createdAt.Location() != time.UTC {
		t.Errorf("created_at = %v (location %v), want non-zero UTC", createdAt, createdAt.Location())
	}
}

func TestProducerPublishTxRejectsInvalidTypedVOWithoutInsert(t *testing.T) {
	opts := DefaultOptions()
	opts.ValueObjectRegistry = serialization.NewRegistry()
	producer := NewProducer(nil, opts, discardProducerLogger())
	tx := &recordingProducerTx{}
	event := newProducerTestEvent()
	event.ChangedValueObjects = map[string]any{
		"Profile": &unregisteredProducerTestVO{Text: "must not be persisted"},
	}

	err := producer.PublishTx(context.Background(), tx, event)
	if !errors.Is(err, serialization.ErrUnregisteredType) {
		t.Fatalf("PublishTx() error = %v, want ErrUnregisteredType", err)
	}
	if tx.execCalls != 0 {
		t.Fatalf("Exec() calls = %d after serialization failure, want 0", tx.execCalls)
	}
	if tx.commitCalls != 0 || tx.rollbackCalls != 0 {
		t.Fatalf("PublishTx() controlled caller transaction on error: Commit=%d Rollback=%d", tx.commitCalls, tx.rollbackCalls)
	}
}

func TestProducerPublishTxRejectsNilTransaction(t *testing.T) {
	opts := DefaultOptions()
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	producer := NewProducer(nil, opts, discardProducerLogger())

	if err := producer.PublishTx(context.Background(), nil, newProducerTestEvent()); err == nil {
		t.Fatal("PublishTx() with nil transaction error = nil")
	}
}

func TestProducerPublishTxWrapsInsertErrors(t *testing.T) {
	opts := DefaultOptions()
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	producer := NewProducer(nil, opts, discardProducerLogger())
	insertErr := errors.New("insert failed")
	tx := &recordingProducerTx{execErr: insertErr}

	err := producer.PublishTx(context.Background(), tx, newProducerTestEvent())
	if !errors.Is(err, insertErr) {
		t.Fatalf("PublishTx() error = %v, want wrapped insert error", err)
	}
	if !strings.Contains(err.Error(), "insert into outbox") {
		t.Fatalf("PublishTx() error = %q, want operation context", err)
	}
}

func TestProducerPublishTxRejectsUnsafeIdentifierWithoutInsert(t *testing.T) {
	opts := DefaultOptions()
	opts.TableName = `events; DROP TABLE important; --`
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	producer := NewProducer(nil, opts, discardProducerLogger())
	tx := &recordingProducerTx{}

	if err := producer.PublishTx(context.Background(), tx, newProducerTestEvent()); err == nil {
		t.Fatal("PublishTx() error = nil for unsafe table identifier")
	}
	if tx.execCalls != 0 {
		t.Fatalf("Exec() calls = %d for unsafe identifier, want 0", tx.execCalls)
	}
}

func TestEventBusPublishTxForwardsToTypedProducer(t *testing.T) {
	opts := DefaultOptions()
	opts.ValueObjectRegistry = newProducerTestRegistry(t)
	bus := New(nil, opts, discardProducerLogger())
	tx := &recordingProducerTx{}

	if err := bus.PublishTx(context.Background(), tx, newProducerTestEvent()); err != nil {
		t.Fatalf("EventBus.PublishTx() error = %v", err)
	}
	if tx.execCalls != 1 || tx.commitCalls != 0 || tx.rollbackCalls != 0 {
		t.Fatalf("EventBus.PublishTx() calls: Exec=%d Commit=%d Rollback=%d, want 1/0/0", tx.execCalls, tx.commitCalls, tx.rollbackCalls)
	}
}
