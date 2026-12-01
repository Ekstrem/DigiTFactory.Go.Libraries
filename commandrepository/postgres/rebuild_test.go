package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	seedworkrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
)

var (
	_ seedworkrepository.RebuildService = (*RebuildService)(nil)
	_ BatchEventReader                  = (*PostgresBatchEventReader)(nil)
	_ RebuildProjector                  = (*rebuildFakeProjector)(nil)
)

var nilRebuildContext context.Context

func TestRebuildMatchesIncrementalApplyDeepSnapshot(t *testing.T) {
	events := rebuildTestEvents()
	filtered := rebuildEventsInContext(events, "Chat")
	reader := &rebuildFakeReader{events: events}
	projector := newRebuildFakeProjector()
	projector.state = rebuildFakeState{
		aggregates: map[uuid.UUID]rebuildFakeAggregate{
			uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff"): {
				current: DomainEventEntry{CommandName: "obsolete"},
			},
		},
		secondary: map[string]rebuildFakeSecondary{"obsolete": {count: 99}},
		cursors:   map[uuid.UUID]int64{uuid.Nil: 99},
		correlation: map[uuid.UUID]EventBatchCursor{
			uuid.Nil: {ID: uuid.Nil, Version: 99},
		},
	}
	service := newRebuildTestService(t, reader, projector, RebuildConfig{
		BatchSize:      2,
		BoundedContext: "Chat",
	})

	if err := service.RebuildAsync(context.Background()); err != nil {
		t.Fatalf("RebuildAsync: %v", err)
	}
	if projector.resetCalls != 1 {
		t.Fatalf("Reset calls = %d, want 1", projector.resetCalls)
	}

	incremental := newRebuildFakeProjector()
	for _, entry := range filtered {
		if err := incremental.Apply(context.Background(), entry); err != nil {
			t.Fatalf("incremental Apply(%s/%d): %v", entry.ID, entry.Version, err)
		}
	}
	assertRebuildSnapshotsEqual(t, incremental.snapshot(), projector.snapshot())

	if len(reader.calls) != 4 {
		t.Fatalf("ReadBatch calls = %d, want 4 (2 + 2 + 1 + empty)", len(reader.calls))
	}
	wantCursors := []*EventBatchCursor{
		nil,
		{ID: filtered[1].ID, Version: filtered[1].Version},
		{ID: filtered[3].ID, Version: filtered[3].Version},
		{ID: filtered[4].ID, Version: filtered[4].Version},
	}
	for i, call := range reader.calls {
		if call.boundedContext != "Chat" {
			t.Errorf("call %d BoundedContext = %q, want Chat", i, call.boundedContext)
		}
		if call.limit != 2 {
			t.Errorf("call %d limit = %d, want 2", i, call.limit)
		}
		assertRebuildCursor(t, call.cursor, wantCursors[i])
	}
	if len(projector.attempts) != len(filtered) {
		t.Fatalf("Apply attempts = %d, want %d", len(projector.attempts), len(filtered))
	}
	for _, entry := range projector.state.aggregates {
		for _, applied := range entry.history {
			if applied.BoundedContext != "Chat" {
				t.Fatalf("wrong-context event reached Apply: %#v", applied)
			}
		}
	}

	// Duplicate and stale delivery must have exactly the same no-op behavior on
	// the direct incremental path and after a clean rebuild.
	for _, target := range []*rebuildFakeProjector{incremental, projector} {
		before := target.snapshot()
		if err := target.Apply(context.Background(), filtered[len(filtered)-1]); err != nil {
			t.Fatalf("duplicate Apply: %v", err)
		}
		if err := target.Apply(context.Background(), filtered[0]); err != nil {
			t.Fatalf("stale Apply: %v", err)
		}
		assertRebuildSnapshotsEqual(t, before, target.snapshot())
	}
	assertRebuildSnapshotsEqual(t, incremental.snapshot(), projector.snapshot())
}

func TestRebuildFailureStopsAndRetryResets(t *testing.T) {
	for _, failure := range []string{"reader", "apply"} {
		t.Run(failure, func(t *testing.T) {
			events := rebuildEventsInContext(rebuildTestEvents(), "Chat")
			failureErr := errors.New(failure + " failed")
			reader := &rebuildFakeReader{events: events}
			projector := newRebuildFakeProjector()
			switch failure {
			case "reader":
				reader.failAt = 3 // Two complete batches have been applied.
				reader.failErr = failureErr
			case "apply":
				projector.failAt = 5 // Two complete batches; fail in the third.
				projector.failErr = failureErr
			}
			service := newRebuildTestService(t, reader, projector, RebuildConfig{BatchSize: 2})

			err := service.RebuildAsync(context.Background())
			if !errors.Is(err, failureErr) {
				t.Fatalf("RebuildAsync error = %v, want wrapped failure", err)
			}
			if !strings.Contains(err.Error(), "rebuild") {
				t.Fatalf("RebuildAsync error lacks operation context: %v", err)
			}
			if len(reader.calls) != 3 {
				t.Fatalf("ReadBatch calls after failure = %d, want 3; replay did not stop", len(reader.calls))
			}
			if failure == "reader" && len(projector.attempts) != 4 {
				t.Fatalf("Apply attempts after read failure = %d, want 4", len(projector.attempts))
			}
			if failure == "apply" && len(projector.attempts) != 5 {
				t.Fatalf("Apply attempts after apply failure = %d, want 5", len(projector.attempts))
			}
			assertRebuildCursor(t, reader.calls[2].cursor, &EventBatchCursor{ID: events[3].ID, Version: events[3].Version})

			reader.failAt = 0
			projector.failAt = 0
			if err := service.RebuildAsync(context.Background()); err != nil {
				t.Fatalf("retry RebuildAsync: %v", err)
			}
			if projector.resetCalls != 2 {
				t.Fatalf("Reset calls after retry = %d, want 2", projector.resetCalls)
			}
			if len(reader.calls) < 4 {
				t.Fatalf("retry did not restart reading: calls = %d", len(reader.calls))
			}
			assertRebuildCursor(t, reader.calls[3].cursor, nil)

			expected := newRebuildFakeProjector()
			for _, entry := range events {
				if err := expected.Apply(context.Background(), entry); err != nil {
					t.Fatalf("expected Apply: %v", err)
				}
			}
			assertRebuildSnapshotsEqual(t, expected.snapshot(), projector.snapshot())
		})
	}
}

func TestRebuildResetErrorStopsBeforeReading(t *testing.T) {
	resetErr := errors.New("reset unavailable")
	reader := &rebuildFakeReader{events: rebuildTestEvents()}
	projector := newRebuildFakeProjector()
	projector.resetErr = resetErr
	service := newRebuildTestService(t, reader, projector, RebuildConfig{BatchSize: 2})

	err := service.RebuildAsync(context.Background())
	if !errors.Is(err, resetErr) {
		t.Fatalf("RebuildAsync error = %v, want wrapped reset error", err)
	}
	if len(reader.calls) != 0 || len(projector.attempts) != 0 {
		t.Fatalf("replay continued after reset failure: reads=%d applies=%d", len(reader.calls), len(projector.attempts))
	}
}

func TestRebuildCancellationPropagates(t *testing.T) {
	t.Run("before reset", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		reader := &rebuildFakeReader{events: rebuildTestEvents()}
		projector := newRebuildFakeProjector()
		service := newRebuildTestService(t, reader, projector, RebuildConfig{BatchSize: 2})

		err := service.RebuildAsync(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("RebuildAsync error = %v, want context.Canceled", err)
		}
		if projector.resetCalls != 0 || len(reader.calls) != 0 {
			t.Fatalf("pre-cancelled rebuild did work: resets=%d reads=%d", projector.resetCalls, len(reader.calls))
		}
	})

	t.Run("during batch apply", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		reader := &rebuildFakeReader{events: rebuildEventsInContext(rebuildTestEvents(), "Chat")}
		projector := newRebuildFakeProjector()
		projector.onApply = cancel
		service := newRebuildTestService(t, reader, projector, RebuildConfig{BatchSize: 2})

		err := service.RebuildAsync(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("RebuildAsync error = %v, want context.Canceled", err)
		}
		if len(projector.attempts) != 1 {
			t.Fatalf("Apply attempts = %d, want 1 before cancellation stops replay", len(projector.attempts))
		}
		if len(reader.calls) != 1 {
			t.Fatalf("ReadBatch calls = %d, want 1; cursor advanced after cancelled batch", len(reader.calls))
		}
	})
}

func TestNewRebuildServiceValidatesDependenciesAndConfig(t *testing.T) {
	reader := &rebuildFakeReader{}
	projector := newRebuildFakeProjector()
	tests := []struct {
		name      string
		reader    BatchEventReader
		projector RebuildProjector
		config    RebuildConfig
	}{
		{name: "nil reader", projector: projector, config: RebuildConfig{BatchSize: 1}},
		{name: "nil projector", reader: reader, config: RebuildConfig{BatchSize: 1}},
		{name: "negative batch", reader: reader, projector: projector, config: RebuildConfig{BatchSize: -1}},
		{name: "batch above maximum", reader: reader, projector: projector, config: RebuildConfig{BatchSize: MaxRebuildBatchSize + 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewRebuildService(test.reader, test.projector, test.config); err == nil {
				t.Fatal("NewRebuildService returned nil error")
			}
		})
	}

	service, err := NewRebuildService(reader, projector, RebuildConfig{})
	if err != nil {
		t.Fatalf("zero config should select defaults: %v", err)
	}
	if service.config.BatchSize != DefaultRebuildBatchSize {
		t.Fatalf("default batch size = %d, want %d", service.config.BatchSize, DefaultRebuildBatchSize)
	}
	if err := service.RebuildAsync(nilRebuildContext); err == nil {
		t.Fatal("RebuildAsync accepted a nil context")
	}
}

func TestRebuildRejectsInvalidReaderBatches(t *testing.T) {
	first := DomainEventEntry{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Version: 1, BoundedContext: "Chat"}
	second := DomainEventEntry{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Version: 1, BoundedContext: "Chat"}
	tests := []struct {
		name  string
		batch []DomainEventEntry
		limit int
	}{
		{name: "over limit", batch: []DomainEventEntry{first, second}, limit: 1},
		{name: "out of order", batch: []DomainEventEntry{second, first}, limit: 2},
		{name: "non advancing cursor", batch: []DomainEventEntry{first, first}, limit: 2},
		{name: "context leaked", batch: []DomainEventEntry{{ID: first.ID, Version: 1, BoundedContext: "Other"}}, limit: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader := &rebuildScriptedReader{batch: test.batch}
			projector := newRebuildFakeProjector()
			service := newRebuildTestService(t, reader, projector, RebuildConfig{BatchSize: test.limit, BoundedContext: "Chat"})
			if err := service.RebuildAsync(context.Background()); err == nil {
				t.Fatal("RebuildAsync accepted an invalid reader batch")
			}
			if len(projector.attempts) != 0 {
				t.Fatalf("Apply called %d times for an invalid batch, want 0", len(projector.attempts))
			}
		})
	}
}

func TestNewPostgresBatchEventReaderValidatesInput(t *testing.T) {
	if _, err := NewPostgresBatchEventReader(nil); err == nil {
		t.Fatal("NewPostgresBatchEventReader accepted nil repository")
	}
	repository := NewFullEventSourcingRepository(nil, DefaultOptions(), testLogger())
	if _, err := NewPostgresBatchEventReader(repository); err == nil {
		t.Fatal("NewPostgresBatchEventReader accepted a repository with nil pool")
	}

	reader := &PostgresBatchEventReader{}
	if _, err := reader.ReadBatch(context.Background(), nil, "", 0); err == nil {
		t.Fatal("ReadBatch accepted zero limit")
	}
	if _, err := reader.ReadBatch(context.Background(), nil, "", MaxRebuildBatchSize+1); err == nil {
		t.Fatal("ReadBatch accepted an excessive limit")
	}
	if _, err := reader.ReadBatch(nilRebuildContext, nil, "", 1); err == nil {
		t.Fatal("ReadBatch accepted nil context")
	}
}

func newRebuildTestService(t *testing.T, reader BatchEventReader, projector RebuildProjector, config RebuildConfig) *RebuildService {
	t.Helper()
	service, err := NewRebuildService(reader, projector, config)
	if err != nil {
		t.Fatalf("NewRebuildService: %v", err)
	}
	return service
}

func rebuildTestEvents() []DomainEventEntry {
	first := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	second := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	other := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	base := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	events := []DomainEventEntry{
		{ID: second, Version: 2, CorrelationToken: uuid.MustParse("20000000-0000-0000-0000-000000000002"), BoundedContext: "Chat", CommandName: "Rename", SubjectName: "subject-b", ChangedValueObjectsJSON: `{"name":"second-renamed"}`, Result: "renamed", CreatedAt: base.Add(4 * time.Hour)},
		{ID: first, Version: 2, CorrelationToken: uuid.MustParse("10000000-0000-0000-0000-000000000002"), BoundedContext: "Chat", CommandName: "ChangeCount", SubjectName: "subject-a", ChangedValueObjectsJSON: `{"count":7}`, Result: "count changed", CreatedAt: base.Add(2 * time.Hour)},
		{ID: other, Version: 1, CorrelationToken: uuid.MustParse("30000000-0000-0000-0000-000000000001"), BoundedContext: "Other", CommandName: "Ignore", SubjectName: "other", ChangedValueObjectsJSON: `{"ignored":true}`, Result: "ignored", CreatedAt: base.Add(5 * time.Hour)},
		{ID: first, Version: 1, CorrelationToken: uuid.MustParse("10000000-0000-0000-0000-000000000001"), BoundedContext: "Chat", CommandName: "Create", SubjectName: "subject-a", ChangedValueObjectsJSON: `{"name":"first","count":1}`, Result: "created", CreatedAt: base},
		{ID: second, Version: 3, CorrelationToken: uuid.MustParse("20000000-0000-0000-0000-000000000003"), BoundedContext: "Chat", CommandName: "Finish", SubjectName: "subject-b", ChangedValueObjectsJSON: `{"status":"finished"}`, Result: "finished", CreatedAt: base.Add(6 * time.Hour)},
		{ID: second, Version: 1, CorrelationToken: uuid.MustParse("20000000-0000-0000-0000-000000000001"), BoundedContext: "Chat", CommandName: "Create", SubjectName: "subject-b", ChangedValueObjectsJSON: `{"name":"second","count":2}`, Result: "created", CreatedAt: base.Add(3 * time.Hour)},
	}
	sort.Slice(events, func(i, j int) bool {
		return rebuildCompareEntries(events[i], events[j]) < 0
	})
	return events
}

func rebuildEventsInContext(events []DomainEventEntry, boundedContext string) []DomainEventEntry {
	var result []DomainEventEntry
	for _, entry := range events {
		if boundedContext == "" || entry.BoundedContext == boundedContext {
			result = append(result, entry)
		}
	}
	return result
}

func rebuildCompareEntries(left, right DomainEventEntry) int {
	if comparison := bytes.Compare(left.ID[:], right.ID[:]); comparison != 0 {
		return comparison
	}
	switch {
	case left.Version < right.Version:
		return -1
	case left.Version > right.Version:
		return 1
	default:
		return 0
	}
}

type rebuildFakeReadCall struct {
	cursor         *EventBatchCursor
	boundedContext string
	limit          int
}

type rebuildFakeReader struct {
	events  []DomainEventEntry
	calls   []rebuildFakeReadCall
	failAt  int
	failErr error
}

func (r *rebuildFakeReader) ReadBatch(ctx context.Context, after *EventBatchCursor, boundedContext string, limit int) ([]DomainEventEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	call := rebuildFakeReadCall{boundedContext: boundedContext, limit: limit}
	if after != nil {
		cursor := *after
		call.cursor = &cursor
	}
	r.calls = append(r.calls, call)
	if r.failAt == len(r.calls) {
		return nil, r.failErr
	}

	start := 0
	if after != nil {
		start = sort.Search(len(r.events), func(i int) bool {
			entry := r.events[i]
			if comparison := bytes.Compare(entry.ID[:], after.ID[:]); comparison != 0 {
				return comparison > 0
			}
			return entry.Version > after.Version
		})
	}
	batch := make([]DomainEventEntry, 0, limit)
	for _, entry := range r.events[start:] {
		if boundedContext != "" && entry.BoundedContext != boundedContext {
			continue
		}
		batch = append(batch, entry)
		if len(batch) == limit {
			break
		}
	}
	return batch, nil
}

type rebuildScriptedReader struct {
	batch []DomainEventEntry
}

func (r *rebuildScriptedReader) ReadBatch(context.Context, *EventBatchCursor, string, int) ([]DomainEventEntry, error) {
	return r.batch, nil
}

type rebuildFakeAggregate struct {
	current DomainEventEntry
	history []DomainEventEntry
}

type rebuildFakeSecondary struct {
	count        int
	latestResult string
	versions     []int64
}

type rebuildFakeState struct {
	aggregates  map[uuid.UUID]rebuildFakeAggregate
	secondary   map[string]rebuildFakeSecondary
	cursors     map[uuid.UUID]int64
	correlation map[uuid.UUID]EventBatchCursor
}

type rebuildFakeProjector struct {
	state      rebuildFakeState
	resetCalls int
	resetErr   error
	attempts   []EventBatchCursor
	failAt     int
	failErr    error
	onApply    func()
}

func newRebuildFakeProjector() *rebuildFakeProjector {
	return &rebuildFakeProjector{state: newRebuildFakeState()}
}

func newRebuildFakeState() rebuildFakeState {
	return rebuildFakeState{
		aggregates:  make(map[uuid.UUID]rebuildFakeAggregate),
		secondary:   make(map[string]rebuildFakeSecondary),
		cursors:     make(map[uuid.UUID]int64),
		correlation: make(map[uuid.UUID]EventBatchCursor),
	}
}

func (p *rebuildFakeProjector) Reset(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.resetCalls++
	if p.resetErr != nil {
		return p.resetErr
	}
	p.state = newRebuildFakeState()
	return nil
}

func (p *rebuildFakeProjector) Apply(ctx context.Context, entry DomainEventEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.attempts = append(p.attempts, EventBatchCursor{ID: entry.ID, Version: entry.Version})
	if p.failAt == len(p.attempts) {
		return p.failErr
	}
	if p.onApply != nil {
		p.onApply()
	}
	if current, ok := p.state.cursors[entry.ID]; ok && entry.Version <= current {
		return nil
	}

	aggregate := p.state.aggregates[entry.ID]
	aggregate.current = entry
	aggregate.history = append(aggregate.history, entry)
	p.state.aggregates[entry.ID] = aggregate

	key := entry.BoundedContext + "/" + entry.CommandName
	secondary := p.state.secondary[key]
	secondary.count++
	secondary.latestResult = entry.Result
	secondary.versions = append(secondary.versions, entry.Version)
	p.state.secondary[key] = secondary
	p.state.cursors[entry.ID] = entry.Version
	p.state.correlation[entry.CorrelationToken] = EventBatchCursor{ID: entry.ID, Version: entry.Version}
	return nil
}

func (p *rebuildFakeProjector) snapshot() rebuildFakeState {
	result := newRebuildFakeState()
	for id, aggregate := range p.state.aggregates {
		aggregate.history = append([]DomainEventEntry(nil), aggregate.history...)
		result.aggregates[id] = aggregate
	}
	for key, secondary := range p.state.secondary {
		secondary.versions = append([]int64(nil), secondary.versions...)
		result.secondary[key] = secondary
	}
	for id, version := range p.state.cursors {
		result.cursors[id] = version
	}
	for token, cursor := range p.state.correlation {
		result.correlation[token] = cursor
	}
	return result
}

func assertRebuildSnapshotsEqual(t *testing.T, want, got rebuildFakeState) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("projection snapshots differ\nwant: %#v\n got: %#v", want, got)
	}
	for id, wantAggregate := range want.aggregates {
		gotAggregate := got.aggregates[id]
		if !reflect.DeepEqual(wantAggregate.current, gotAggregate.current) {
			t.Errorf("aggregate %s full current entry differs\nwant: %#v\n got: %#v", id, wantAggregate.current, gotAggregate.current)
		}
	}
}

func assertRebuildCursor(t *testing.T, got, want *EventBatchCursor) {
	t.Helper()
	if got == nil || want == nil {
		if got != nil || want != nil {
			t.Fatalf("cursor = %s, want %s", formatRebuildTestCursor(got), formatRebuildTestCursor(want))
		}
		return
	}
	if *got != *want {
		t.Fatalf("cursor = %s, want %s", formatRebuildTestCursor(got), formatRebuildTestCursor(want))
	}
}

func formatRebuildTestCursor(cursor *EventBatchCursor) string {
	if cursor == nil {
		return "start"
	}
	return fmt.Sprintf("%s/%d", cursor.ID, cursor.Version)
}
