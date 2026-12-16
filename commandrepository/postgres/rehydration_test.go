package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	seedworkrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type fakeModel struct {
	ID               uuid.UUID
	Version          int64
	CorrelationToken uuid.UUID
	BoundedContext   string
	CommandName      string
	SubjectName      string
	Result           string
	CreatedAt        time.Time
	Name             string
	Count            int
	Status           string
	AppliedVersions  []int64
}

type fakeChanges struct {
	Name   *string `json:"name"`
	Count  *int    `json:"count"`
	Status *string `json:"status"`
}

func fakeEmptyModel(id uuid.UUID) (fakeModel, error) {
	return fakeModel{ID: id, Status: "unchanged"}, nil
}

func fakeApplyEvent(state fakeModel, entry DomainEventEntry) (fakeModel, error) {
	var changes fakeChanges
	if err := json.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &changes); err != nil {
		return fakeModel{}, fmt.Errorf("decode fake changes: %w", err)
	}
	if changes.Name != nil {
		state.Name = *changes.Name
	}
	if changes.Count != nil {
		state.Count = *changes.Count
	}
	if changes.Status != nil {
		state.Status = *changes.Status
	}

	// Metadata is deliberately replaced on every event, while absent changes
	// leave the corresponding accumulated state untouched.
	state.Version = entry.Version
	state.CorrelationToken = entry.CorrelationToken
	state.BoundedContext = entry.BoundedContext
	state.CommandName = entry.CommandName
	state.SubjectName = entry.SubjectName
	state.Result = entry.Result
	state.CreatedAt = entry.CreatedAt
	state.AppliedVersions = append(state.AppliedVersions, entry.Version)
	return state, nil
}

type fakeEventReader struct {
	getByID        func(context.Context, uuid.UUID) ([]DomainEventEntry, error)
	throughVersion func(context.Context, uuid.UUID, int64) ([]DomainEventEntry, error)
	byCorrelation  func(context.Context, uuid.UUID) (*DomainEventEntry, error)
}

func (r *fakeEventReader) GetByID(ctx context.Context, id uuid.UUID) ([]DomainEventEntry, error) {
	if r.getByID == nil {
		return nil, errors.New("unexpected GetByID call")
	}
	return r.getByID(ctx, id)
}

func (r *fakeEventReader) GetByIDThroughVersion(ctx context.Context, id uuid.UUID, version int64) ([]DomainEventEntry, error) {
	if r.throughVersion == nil {
		return nil, errors.New("unexpected GetByIDThroughVersion call")
	}
	return r.throughVersion(ctx, id, version)
}

func (r *fakeEventReader) GetByCorrelationToken(ctx context.Context, token uuid.UUID) (*DomainEventEntry, error) {
	if r.byCorrelation == nil {
		return nil, errors.New("unexpected GetByCorrelationToken call")
	}
	return r.byCorrelation(ctx, token)
}

func newFakeRehydrator(t *testing.T) *Rehydrator[fakeModel] {
	t.Helper()
	rehydrator, err := NewRehydrator[fakeModel](fakeEmptyModel, fakeApplyEvent)
	if err != nil {
		t.Fatalf("NewRehydrator: %v", err)
	}
	return rehydrator
}

func fakeStream(id uuid.UUID) []DomainEventEntry {
	return []DomainEventEntry{
		{
			ID:                      id,
			Version:                 1,
			CorrelationToken:        uuid.MustParse("00000000-0000-0000-0000-000000000001"),
			BoundedContext:          "Chat",
			CommandName:             "Create",
			SubjectName:             "first subject",
			ChangedValueObjectsJSON: `{"name":"aggregate","count":1}`,
			Result:                  "created",
			CreatedAt:               time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC),
		},
		{
			ID:                      id,
			Version:                 2,
			CorrelationToken:        uuid.MustParse("00000000-0000-0000-0000-000000000002"),
			BoundedContext:          "Chat",
			CommandName:             "ChangeCount",
			SubjectName:             "second subject",
			ChangedValueObjectsJSON: `{"count":7}`,
			Result:                  "count changed",
			CreatedAt:               time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC),
		},
		{
			ID:                      id,
			Version:                 3,
			CorrelationToken:        uuid.MustParse("00000000-0000-0000-0000-000000000003"),
			BoundedContext:          "Chat",
			CommandName:             "Finish",
			SubjectName:             "last subject",
			ChangedValueObjectsJSON: `{"status":"finished"}`,
			Result:                  "finished result",
			CreatedAt:               time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC),
		},
	}
}

func TestNewRehydratorRejectsMissingCallbacks(t *testing.T) {
	if _, err := NewRehydrator[fakeModel](nil, fakeApplyEvent); err == nil {
		t.Fatal("NewRehydrator accepted a nil Empty callback")
	}
	if _, err := NewRehydrator[fakeModel](fakeEmptyModel, nil); err == nil {
		t.Fatal("NewRehydrator accepted a nil Apply callback")
	}
}

func TestRehydratorSortsCopyAndPreservesAccumulatedState(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	shuffled := []DomainEventEntry{entries[2], entries[0], entries[1]}
	before := slices.Clone(shuffled)

	state, err := newFakeRehydrator(t).Rehydrate(id, shuffled)
	if err != nil {
		t.Fatalf("Rehydrate: %v", err)
	}
	if !slices.Equal(shuffled, before) {
		t.Fatalf("Rehydrate mutated input order\n got: %#v\nwant: %#v", shuffled, before)
	}
	if !slices.Equal(state.AppliedVersions, []int64{1, 2, 3}) {
		t.Fatalf("apply order = %v, want [1 2 3]", state.AppliedVersions)
	}
	assertLatestFakeModel(t, state, id, entries[2])
}

func TestAggregateModelRepositoryLatestReturnsOneItemList(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	reader := &fakeEventReader{
		getByID: func(_ context.Context, gotID uuid.UUID) ([]DomainEventEntry, error) {
			if gotID != id {
				t.Fatalf("GetByID id = %s, want %s", gotID, id)
			}
			return []DomainEventEntry{entries[1], entries[2], entries[0]}, nil
		},
	}
	repository := NewAggregateModelRepository[fakeModel](reader, newFakeRehydrator(t))

	models, err := repository.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("latest model count = %d, want 1", len(models))
	}
	assertLatestFakeModel(t, models[0], id, entries[2])
}

func TestAggregateModelRepositoryHistoricalReplayStopsAtRequestedVersion(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	reader := &fakeEventReader{
		throughVersion: func(_ context.Context, gotID uuid.UUID, version int64) ([]DomainEventEntry, error) {
			if gotID != id || version != 2 {
				t.Fatalf("GetByIDThroughVersion(%s, %d), want (%s, 2)", gotID, version, id)
			}
			return []DomainEventEntry{entries[1], entries[0]}, nil
		},
	}
	repository := NewAggregateModelRepository[fakeModel](reader, newFakeRehydrator(t))

	model, err := repository.GetByIDAndVersion(context.Background(), id, 2)
	if err != nil {
		t.Fatalf("GetByIDAndVersion: %v", err)
	}
	if !slices.Equal(model.AppliedVersions, []int64{1, 2}) {
		t.Fatalf("historical apply order = %v, want [1 2]", model.AppliedVersions)
	}
	if model.Name != "aggregate" || model.Count != 7 || model.Status != "unchanged" {
		t.Errorf("historical accumulated state = name %q, count %d, status %q", model.Name, model.Count, model.Status)
	}
	assertFakeModelMetadata(t, model, id, entries[1])
}

func TestAggregateModelRepositoryCorrelationReplaysStreamThroughMatchedEvent(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	token := entries[1].CorrelationToken
	reader := &fakeEventReader{
		byCorrelation: func(_ context.Context, gotToken uuid.UUID) (*DomainEventEntry, error) {
			if gotToken != token {
				t.Fatalf("correlation token = %s, want %s", gotToken, token)
			}
			matched := entries[1]
			return &matched, nil
		},
		throughVersion: func(_ context.Context, gotID uuid.UUID, version int64) ([]DomainEventEntry, error) {
			if gotID != id || version != 2 {
				t.Fatalf("correlation history lookup = (%s, %d), want (%s, 2)", gotID, version, id)
			}
			return []DomainEventEntry{entries[0], entries[1]}, nil
		},
	}
	repository := NewAggregateModelRepository[fakeModel](reader, newFakeRehydrator(t))

	model, err := repository.GetByCorrelationToken(context.Background(), token)
	if err != nil {
		t.Fatalf("GetByCorrelationToken: %v", err)
	}
	if !slices.Equal(model.AppliedVersions, []int64{1, 2}) {
		t.Fatalf("correlation apply order = %v, want [1 2]", model.AppliedVersions)
	}
	if model.Name != "aggregate" || model.Count != 7 || model.Status != "unchanged" {
		t.Errorf("correlation accumulated state = name %q, count %d, status %q", model.Name, model.Count, model.Status)
	}
	assertFakeModelMetadata(t, model, id, entries[1])
}

func TestAggregateModelRepositoryEmptyLatestStreamReturnsEmptyList(t *testing.T) {
	emptyCalls := 0
	rehydrator, err := NewRehydrator[fakeModel](func(id uuid.UUID) (fakeModel, error) {
		emptyCalls++
		return fakeEmptyModel(id)
	}, fakeApplyEvent)
	if err != nil {
		t.Fatalf("NewRehydrator: %v", err)
	}
	reader := &fakeEventReader{
		getByID: func(context.Context, uuid.UUID) ([]DomainEventEntry, error) {
			return nil, nil
		},
	}
	repository := NewAggregateModelRepository[fakeModel](reader, rehydrator)

	models, err := repository.GetByID(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("GetByID empty stream: %v", err)
	}
	if models == nil || len(models) != 0 {
		t.Fatalf("empty stream models = %#v, want non-nil empty list", models)
	}
	if emptyCalls != 0 {
		t.Fatalf("Empty callback calls = %d, want 0 for an empty stream", emptyCalls)
	}
}

func TestAggregateModelRepositoryAbsentHistoryReturnsTypedNotFound(t *testing.T) {
	id := uuid.New()
	reader := &fakeEventReader{
		throughVersion: func(context.Context, uuid.UUID, int64) ([]DomainEventEntry, error) {
			return []DomainEventEntry{}, nil
		},
	}
	repository := NewAggregateModelRepository[fakeModel](reader, newFakeRehydrator(t))

	_, err := repository.GetByIDAndVersion(context.Background(), id, 42)
	assertAggregateNotFound(t, err, id, 42, uuid.Nil)
}

func TestAggregateModelRepositoryAbsentCorrelationReturnsTypedNotFound(t *testing.T) {
	token := uuid.New()
	tests := []struct {
		name   string
		reader *fakeEventReader
	}{
		{
			name: "reader no rows",
			reader: &fakeEventReader{byCorrelation: func(context.Context, uuid.UUID) (*DomainEventEntry, error) {
				return nil, pgx.ErrNoRows
			}},
		},
		{
			name: "nil matched entry",
			reader: &fakeEventReader{byCorrelation: func(context.Context, uuid.UUID) (*DomainEventEntry, error) {
				return nil, nil
			}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repository := NewAggregateModelRepository[fakeModel](tc.reader, newFakeRehydrator(t))
			_, err := repository.GetByCorrelationToken(context.Background(), token)
			assertAggregateNotFound(t, err, uuid.Nil, 0, token)
		})
	}
}

func TestAggregateModelRepositoryCorrelationWithAbsentHistoryReturnsTypedNotFound(t *testing.T) {
	id := uuid.New()
	token := uuid.New()
	reader := &fakeEventReader{
		byCorrelation: func(context.Context, uuid.UUID) (*DomainEventEntry, error) {
			return &DomainEventEntry{ID: id, Version: 9, CorrelationToken: token}, nil
		},
		throughVersion: func(context.Context, uuid.UUID, int64) ([]DomainEventEntry, error) {
			return nil, nil
		},
	}
	repository := NewAggregateModelRepository[fakeModel](reader, newFakeRehydrator(t))

	_, err := repository.GetByCorrelationToken(context.Background(), token)
	assertAggregateNotFound(t, err, id, 9, token)
}

func TestRehydratorWrapsCallbackErrors(t *testing.T) {
	id := uuid.New()
	emptyErr := errors.New("empty callback failed")
	rehydrator, err := NewRehydrator[fakeModel](func(uuid.UUID) (fakeModel, error) {
		return fakeModel{}, emptyErr
	}, fakeApplyEvent)
	if err != nil {
		t.Fatalf("NewRehydrator with failing Empty: %v", err)
	}
	_, err = rehydrator.Rehydrate(id, fakeStream(id)[:1])
	if !errors.Is(err, emptyErr) || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("Empty error = %v, want wrapped callback error with operation context", err)
	}

	applyErr := errors.New("apply callback failed")
	rehydrator, err = NewRehydrator[fakeModel](fakeEmptyModel, func(state fakeModel, entry DomainEventEntry) (fakeModel, error) {
		if entry.Version == 2 {
			return fakeModel{}, applyErr
		}
		return fakeApplyEvent(state, entry)
	})
	if err != nil {
		t.Fatalf("NewRehydrator with failing Apply: %v", err)
	}
	entries := fakeStream(id)
	_, err = rehydrator.Rehydrate(id, []DomainEventEntry{entries[2], entries[1], entries[0]})
	if !errors.Is(err, applyErr) || !strings.Contains(err.Error(), "version 2") {
		t.Fatalf("Apply error = %v, want wrapped callback error with event version", err)
	}
}

func TestAggregateModelRepositoryWrapsReaderErrors(t *testing.T) {
	readerErr := errors.New("reader failed")
	id := uuid.New()
	token := uuid.New()

	tests := []struct {
		name   string
		call   func(*AggregateModelRepository[fakeModel]) error
		reader *fakeEventReader
	}{
		{
			name: "latest",
			reader: &fakeEventReader{getByID: func(context.Context, uuid.UUID) ([]DomainEventEntry, error) {
				return nil, readerErr
			}},
			call: func(repository *AggregateModelRepository[fakeModel]) error {
				_, err := repository.GetByID(context.Background(), id)
				return err
			},
		},
		{
			name: "historical",
			reader: &fakeEventReader{throughVersion: func(context.Context, uuid.UUID, int64) ([]DomainEventEntry, error) {
				return nil, readerErr
			}},
			call: func(repository *AggregateModelRepository[fakeModel]) error {
				_, err := repository.GetByIDAndVersion(context.Background(), id, 2)
				return err
			},
		},
		{
			name: "correlation lookup",
			reader: &fakeEventReader{byCorrelation: func(context.Context, uuid.UUID) (*DomainEventEntry, error) {
				return nil, readerErr
			}},
			call: func(repository *AggregateModelRepository[fakeModel]) error {
				_, err := repository.GetByCorrelationToken(context.Background(), token)
				return err
			},
		},
		{
			name: "correlation history",
			reader: &fakeEventReader{
				byCorrelation: func(context.Context, uuid.UUID) (*DomainEventEntry, error) {
					return &DomainEventEntry{ID: id, Version: 2}, nil
				},
				throughVersion: func(context.Context, uuid.UUID, int64) ([]DomainEventEntry, error) {
					return nil, readerErr
				},
			},
			call: func(repository *AggregateModelRepository[fakeModel]) error {
				_, err := repository.GetByCorrelationToken(context.Background(), token)
				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repository := NewAggregateModelRepository[fakeModel](tc.reader, newFakeRehydrator(t))
			if err := tc.call(repository); !errors.Is(err, readerErr) {
				t.Fatalf("reader error = %v, want errors.Is(readerErr)", err)
			}
		})
	}
}

func assertLatestFakeModel(t *testing.T, model fakeModel, id uuid.UUID, last DomainEventEntry) {
	t.Helper()
	if model.Name != "aggregate" || model.Count != 7 || model.Status != "finished" {
		t.Errorf("latest accumulated state = name %q, count %d, status %q", model.Name, model.Count, model.Status)
	}
	assertFakeModelMetadata(t, model, id, last)
}

func assertFakeModelMetadata(t *testing.T, model fakeModel, id uuid.UUID, last DomainEventEntry) {
	t.Helper()
	if model.ID != id || model.Version != last.Version || model.CorrelationToken != last.CorrelationToken ||
		model.BoundedContext != last.BoundedContext || model.CommandName != last.CommandName ||
		model.SubjectName != last.SubjectName || model.Result != last.Result || !model.CreatedAt.Equal(last.CreatedAt) {
		t.Errorf("model metadata = %#v, want metadata and resulting version from entry %#v", model, last)
	}
}

func assertAggregateNotFound(t *testing.T, err error, id uuid.UUID, version int64, token uuid.UUID) {
	t.Helper()
	if !errors.Is(err, ErrAggregateNotFound) {
		t.Fatalf("error = %v, want errors.Is(ErrAggregateNotFound)", err)
	}
	var notFound *AggregateNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T %v, want *AggregateNotFoundError", err, err)
	}
	if notFound.ID != id || notFound.Version != version || notFound.CorrelationToken != token {
		t.Errorf("not-found details = %#v, want id=%s version=%d token=%s", notFound, id, version, token)
	}
}

var (
	_ EventReader                                         = (*FullEventSourcingRepository)(nil)
	_ EventReader                                         = (*fakeEventReader)(nil)
	_ seedworkrepository.AnemicModelRepository[fakeModel] = (*AggregateModelRepository[fakeModel])(nil)
)
