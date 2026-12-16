package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type consumerTestHandler func(context.Context, *events.DomainEvent) error

func (h consumerTestHandler) HandleEvent(ctx context.Context, event *events.DomainEvent) error {
	return h(ctx, event)
}

type consumerTestRow struct {
	id       uuid.UUID
	envelope Envelope
}

type fakeConsumerRows struct {
	rows       []consumerTestRow
	position   int
	scanErr    error
	scanErrRow int
	iterErr    error
	closed     bool
	closeCalls int
	events     *[]string
}

func (r *fakeConsumerRows) Close() {
	r.closed = true
	r.closeCalls++
	if r.events != nil {
		*r.events = append(*r.events, "rows.Close")
	}
}

func (r *fakeConsumerRows) Err() error { return r.iterErr }

func (r *fakeConsumerRows) CommandTag() pgconn.CommandTag { return pgconn.CommandTag{} }

func (r *fakeConsumerRows) FieldDescriptions() []pgconn.FieldDescription { return nil }

func (r *fakeConsumerRows) Next() bool {
	if r.closed || r.position >= len(r.rows) {
		return false
	}
	r.position++
	return true
}

func (r *fakeConsumerRows) Scan(dest ...any) error {
	if r.scanErr != nil && r.position-1 == r.scanErrRow {
		return r.scanErr
	}
	row := r.rows[r.position-1]
	envelope := row.envelope
	values := []any{
		row.id,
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
		envelope.CreatedAt,
	}
	if len(dest) != len(values) {
		return fmt.Errorf("fake Scan destination count = %d, want %d", len(dest), len(values))
	}
	for i := range dest {
		reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(values[i]))
	}
	return nil
}

func (r *fakeConsumerRows) Values() ([]any, error) { return nil, errors.New("not implemented") }
func (r *fakeConsumerRows) RawValues() [][]byte    { return nil }
func (r *fakeConsumerRows) Conn() *pgx.Conn        { return nil }

type fakeConsumerTx struct {
	pgx.Tx
	rows          *fakeConsumerRows
	queryErr      error
	execErr       error
	commitErr     error
	query         string
	queryArgs     []any
	execQuery     string
	execArgs      []any
	execCalls     int
	commitCalls   int
	rollbackCalls int
	events        *[]string
}

func (tx *fakeConsumerTx) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	tx.query = query
	tx.queryArgs = append([]any(nil), args...)
	if tx.events != nil {
		*tx.events = append(*tx.events, "query")
	}
	if tx.queryErr != nil {
		return nil, tx.queryErr
	}
	return tx.rows, nil
}

func (tx *fakeConsumerTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	tx.execCalls++
	tx.execQuery = query
	tx.execArgs = append([]any(nil), args...)
	if tx.events != nil {
		*tx.events = append(*tx.events, "exec")
	}
	if tx.execErr != nil {
		return pgconn.CommandTag{}, tx.execErr
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (tx *fakeConsumerTx) Commit(context.Context) error {
	tx.commitCalls++
	if tx.events != nil {
		*tx.events = append(*tx.events, "commit")
	}
	return tx.commitErr
}

func (tx *fakeConsumerTx) Rollback(context.Context) error {
	tx.rollbackCalls++
	if tx.events != nil {
		*tx.events = append(*tx.events, "rollback")
	}
	return nil
}

type fakeConsumerDB struct {
	tx         *fakeConsumerTx
	beginErr   error
	beginCalls int
}

func (db *fakeConsumerDB) Begin(context.Context) (pgx.Tx, error) {
	db.beginCalls++
	if db.beginErr != nil {
		return nil, db.beginErr
	}
	return db.tx, nil
}

func newConsumerTestEnvelope() Envelope {
	return Envelope{
		BoundedContext:          "Consumer.Bounded",
		ContextName:             "Consumer.Context",
		AggregateID:             uuid.MustParse("31000000-0000-0000-0000-000000000001"),
		Version:                 41,
		CorrelationToken:        uuid.MustParse("32000000-0000-0000-0000-000000000002"),
		CommandName:             "ChangeProfile",
		SubjectName:             "subject-1",
		CommandVersion:          1042,
		ChangedValueObjectsJSON: "[]",
		MsVersion:               17,
		Result:                  result.WithWarnings.String(),
		Reason:                  "warning",
		CreatedAt:               time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC),
	}
}

func newConsumerUnitFixture(t *testing.T, rows ...consumerTestRow) (*Consumer, *fakeConsumerDB, *fakeConsumerTx, *[]string) {
	t.Helper()
	eventLog := []string{}
	fakeRows := &fakeConsumerRows{rows: rows, events: &eventLog}
	tx := &fakeConsumerTx{rows: fakeRows, events: &eventLog}
	db := &fakeConsumerDB{tx: tx}
	opts := DefaultOptions()
	opts.BatchSize = 7
	consumer := NewConsumer(nil, opts, discardProducerLogger())
	consumer.db = db
	return consumer, db, tx, &eventLog
}

func TestConsumerPollBatchClaimsClosesRowsThenDispatchesAndCommits(t *testing.T) {
	envelope := newConsumerTestEnvelope()
	rowID := uuid.New()
	consumer, db, tx, eventLog := newConsumerUnitFixture(t, consumerTestRow{id: rowID, envelope: envelope})
	var got *events.DomainEvent
	consumer.Subscribe(envelope.BoundedContext, consumerTestHandler(func(_ context.Context, event *events.DomainEvent) error {
		*eventLog = append(*eventLog, "handler")
		got = event
		return nil
	}))

	if err := consumer.pollBatch(context.Background()); err != nil {
		t.Fatalf("pollBatch() error = %v", err)
	}
	if db.beginCalls != 1 || tx.commitCalls != 1 {
		t.Fatalf("transaction calls: Begin=%d Commit=%d, want 1/1", db.beginCalls, tx.commitCalls)
	}
	if tx.rows.closed != true || tx.rows.closeCalls == 0 {
		t.Fatal("pollBatch() did not close claimed rows")
	}
	wantEvent, err := NewDomainEventSerializer(consumer.options).FromEnvelope(&envelope)
	if err != nil {
		t.Fatalf("FromEnvelope() fixture error = %v", err)
	}
	if !reflect.DeepEqual(got, wantEvent) {
		t.Errorf("dispatched event =\n%#v\nwant\n%#v", got, wantEvent)
	}

	query := strings.Join(strings.Fields(tx.query), " ")
	for _, fragment := range []string{
		`SELECT id, bounded_context, COALESCE(context_name, bounded_context), aggregate_id, version,`,
		`COALESCE(microservice_version, 0), result, COALESCE(reason, ''), created_at`,
		`FROM "public"."domain_events_outbox"`,
		`WHERE processed_at IS NULL`,
		`ORDER BY created_at, id`,
		`LIMIT $1`,
		`FOR UPDATE SKIP LOCKED`,
	} {
		if !strings.Contains(query, fragment) {
			t.Errorf("claim query %q does not contain %q", query, fragment)
		}
	}
	if len(tx.queryArgs) != 1 || tx.queryArgs[0] != consumer.options.BatchSize {
		t.Errorf("claim arguments = %#v, want BatchSize %d", tx.queryArgs, consumer.options.BatchSize)
	}
	if tx.execCalls != 1 || !strings.Contains(tx.execQuery, "processed_at = NOW()") {
		t.Errorf("processed update: calls=%d query=%q", tx.execCalls, tx.execQuery)
	}
	if len(tx.execArgs) != 1 || !reflect.DeepEqual(tx.execArgs[0], []uuid.UUID{rowID}) {
		t.Errorf("processed IDs = %#v, want [%s]", tx.execArgs, rowID)
	}

	wantOrder := []string{"query", "rows.Close", "handler", "exec", "commit", "rollback"}
	if !reflect.DeepEqual(*eventLog, wantOrder) {
		t.Errorf("operation order = %v, want %v", *eventLog, wantOrder)
	}
}

func TestConsumerPollBatchFailuresRemainUnprocessedAndReturnErrors(t *testing.T) {
	handlerErr := errors.New("handler failed")
	tests := []struct {
		name        string
		envelope    Envelope
		subscribe   bool
		handler     consumerTestHandler
		want        error
		wantHandler int
	}{
		{
			name:      "deserialize",
			envelope:  newConsumerTestEnvelope(),
			subscribe: true,
			handler: func(context.Context, *events.DomainEvent) error {
				t.Error("handler called for malformed envelope")
				return nil
			},
		},
		{
			name:     "no handler",
			envelope: newConsumerTestEnvelope(),
			want:     ErrNoEventHandlers,
		},
		{
			name:      "second handler fails",
			envelope:  newConsumerTestEnvelope(),
			subscribe: true,
			handler: func(context.Context, *events.DomainEvent) error {
				return handlerErr
			},
			want:        handlerErr,
			wantHandler: 1,
		},
	}
	tests[0].envelope.ChangedValueObjectsJSON = `[`

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			consumer, _, tx, _ := newConsumerUnitFixture(t, consumerTestRow{id: uuid.New(), envelope: test.envelope})
			handlerCalls := 0
			if test.subscribe {
				consumer.Subscribe(test.envelope.BoundedContext, consumerTestHandler(func(context.Context, *events.DomainEvent) error {
					handlerCalls++
					return nil
				}))
				consumer.Subscribe(test.envelope.BoundedContext, test.handler)
			}
			err := consumer.pollBatch(context.Background())
			if err == nil {
				t.Fatal("pollBatch() error = nil")
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Errorf("pollBatch() error = %v, want %v", err, test.want)
			}
			if handlerCalls != test.wantHandler {
				t.Errorf("successful handler calls = %d, want %d", handlerCalls, test.wantHandler)
			}
			if tx.execCalls != 0 {
				t.Errorf("processed update calls = %d, want 0", tx.execCalls)
			}
			if tx.commitCalls != 1 {
				t.Errorf("Commit() calls = %d, want 1 to release row locks", tx.commitCalls)
			}
		})
	}
}

func TestConsumerPollBatchCommitsOnlySuccessfulRowsAndReportsAllFailures(t *testing.T) {
	goodEnvelope := newConsumerTestEnvelope()
	badHandlerEnvelope := newConsumerTestEnvelope()
	badHandlerEnvelope.AggregateID = uuid.New()
	malformedEnvelope := newConsumerTestEnvelope()
	malformedEnvelope.AggregateID = uuid.New()
	malformedEnvelope.ChangedValueObjectsJSON = `[`
	goodID := uuid.New()
	handlerErr := errors.New("reject this aggregate")
	consumer, _, tx, _ := newConsumerUnitFixture(t,
		consumerTestRow{id: goodID, envelope: goodEnvelope},
		consumerTestRow{id: uuid.New(), envelope: badHandlerEnvelope},
		consumerTestRow{id: uuid.New(), envelope: malformedEnvelope},
	)
	consumer.Subscribe(goodEnvelope.BoundedContext, consumerTestHandler(func(_ context.Context, event *events.DomainEvent) error {
		if event.AggregateID == badHandlerEnvelope.AggregateID {
			return handlerErr
		}
		return nil
	}))

	err := consumer.pollBatch(context.Background())
	if !errors.Is(err, handlerErr) {
		t.Fatalf("pollBatch() error = %v, want handler error", err)
	}
	if tx.execCalls != 1 || !reflect.DeepEqual(tx.execArgs[0], []uuid.UUID{goodID}) {
		t.Fatalf("processed update = calls %d, args %#v; want only successful row %s", tx.execCalls, tx.execArgs, goodID)
	}
	if tx.commitCalls != 1 {
		t.Fatalf("Commit() calls = %d, want 1", tx.commitCalls)
	}
}

func TestConsumerPollBatchChecksRowsErrorsBeforeDispatch(t *testing.T) {
	iterationErr := errors.New("row iteration failed")
	envelope := newConsumerTestEnvelope()
	consumer, _, tx, _ := newConsumerUnitFixture(t, consumerTestRow{id: uuid.New(), envelope: envelope})
	tx.rows.iterErr = iterationErr
	handlerCalls := 0
	consumer.Subscribe(envelope.BoundedContext, consumerTestHandler(func(context.Context, *events.DomainEvent) error {
		handlerCalls++
		return nil
	}))

	err := consumer.pollBatch(context.Background())
	if !errors.Is(err, iterationErr) {
		t.Fatalf("pollBatch() error = %v, want rows.Err", err)
	}
	if handlerCalls != 0 || tx.execCalls != 0 || tx.commitCalls != 0 {
		t.Errorf("after rows.Err: handlers=%d updates=%d commits=%d, want 0/0/0", handlerCalls, tx.execCalls, tx.commitCalls)
	}
	if !tx.rows.closed {
		t.Error("rows were not closed after iteration error")
	}
}

func TestConsumerPollBatchReturnsCommitError(t *testing.T) {
	commitErr := errors.New("commit failed")
	envelope := newConsumerTestEnvelope()
	consumer, _, tx, _ := newConsumerUnitFixture(t, consumerTestRow{id: uuid.New(), envelope: envelope})
	tx.commitErr = commitErr
	consumer.Subscribe(envelope.BoundedContext, consumerTestHandler(func(context.Context, *events.DomainEvent) error { return nil }))

	if err := consumer.pollBatch(context.Background()); !errors.Is(err, commitErr) {
		t.Fatalf("pollBatch() error = %v, want commit error", err)
	}
	if tx.execCalls != 1 {
		t.Fatalf("processed update calls = %d, want 1 before attempted commit", tx.execCalls)
	}
}

func TestConsumerStartConsumingIsIdempotentAndReportsInitializationErrors(t *testing.T) {
	consumer := NewConsumer(nil, DefaultOptions(), discardProducerLogger())
	var initializeCalls atomic.Int32
	initializationErr := errors.New("initialization failed")
	consumer.initialize = func(context.Context) error {
		initializeCalls.Add(1)
		return initializationErr
	}
	if err := consumer.StartConsuming(context.Background()); !errors.Is(err, initializationErr) {
		t.Fatalf("StartConsuming() error = %v, want initialization error", err)
	}
	consumer.Stop()

	consumer.initialize = func(context.Context) error {
		initializeCalls.Add(1)
		return nil
	}
	pollStarted := make(chan struct{})
	var pollOnce sync.Once
	consumer.pollBatchFn = func(ctx context.Context) error {
		pollOnce.Do(func() { close(pollStarted) })
		<-ctx.Done()
		return ctx.Err()
	}
	consumer.options.PollingInterval = time.Millisecond
	if err := consumer.StartConsuming(context.Background()); err != nil {
		t.Fatalf("StartConsuming() retry error = %v", err)
	}
	if err := consumer.StartConsuming(context.Background()); err != nil {
		t.Fatalf("second StartConsuming() error = %v", err)
	}
	select {
	case <-pollStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("polling goroutine did not start")
	}
	consumer.Stop()
	consumer.Stop()
	if got := initializeCalls.Load(); got != 2 {
		t.Errorf("Initialize calls = %d, want one failed attempt and one actual start", got)
	}
}

func TestConsumerStopCancelsAndWaitsForInflightPoll(t *testing.T) {
	consumer := NewConsumer(nil, DefaultOptions(), discardProducerLogger())
	consumer.options.PollingInterval = time.Millisecond
	consumer.initialize = func(context.Context) error { return nil }
	pollStarted := make(chan struct{})
	releasePoll := make(chan struct{})
	pollReturned := make(chan struct{})
	consumer.pollBatchFn = func(context.Context) error {
		close(pollStarted)
		<-releasePoll // Deliberately ignore cancellation to prove Stop waits for real work.
		close(pollReturned)
		return nil
	}
	if err := consumer.StartConsuming(context.Background()); err != nil {
		t.Fatalf("StartConsuming() error = %v", err)
	}
	select {
	case <-pollStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("poll did not start")
	}
	stopReturned := make(chan struct{})
	go func() {
		consumer.Stop()
		close(stopReturned)
	}()
	select {
	case <-stopReturned:
		t.Fatal("Stop() returned while poll was still in flight")
	case <-time.After(75 * time.Millisecond):
	}
	close(releasePoll)
	select {
	case <-stopReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() did not return after poll was released")
	}
	select {
	case <-pollReturned:
	default:
		t.Fatal("Stop() returned before the poll function returned")
	}
}

func TestConsumerPollErrorsAreObservableAsynchronously(t *testing.T) {
	consumer := NewConsumer(nil, DefaultOptions(), discardProducerLogger())
	consumer.options.PollingInterval = time.Millisecond
	consumer.initialize = func(context.Context) error { return nil }
	pollErr := errors.New("observable poll failure")
	consumer.pollBatchFn = func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return pollErr
		}
	}
	if err := consumer.StartConsuming(context.Background()); err != nil {
		t.Fatalf("StartConsuming() error = %v", err)
	}
	defer consumer.Stop()
	select {
	case err := <-consumer.Errors():
		if !errors.Is(err, pollErr) {
			t.Fatalf("Errors() = %v, want %v", err, pollErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("poll error was not observable on Errors()")
	}
}
