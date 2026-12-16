package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	seedworkrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type fakeSnapshotReplayReader struct {
	latest        func(context.Context, uuid.UUID) (SnapshotReplay, error)
	through       func(context.Context, uuid.UUID, int64) (SnapshotReplay, error)
	byCorrelation func(context.Context, uuid.UUID) (*DomainEventEntry, error)
}

func (r *fakeSnapshotReplayReader) GetLatestSnapshotReplay(ctx context.Context, id uuid.UUID) (SnapshotReplay, error) {
	if r.latest == nil {
		return SnapshotReplay{}, errors.New("unexpected GetLatestSnapshotReplay call")
	}
	return r.latest(ctx, id)
}

func (r *fakeSnapshotReplayReader) GetSnapshotReplayThroughVersion(ctx context.Context, id uuid.UUID, version int64) (SnapshotReplay, error) {
	if r.through == nil {
		return SnapshotReplay{}, errors.New("unexpected GetSnapshotReplayThroughVersion call")
	}
	return r.through(ctx, id, version)
}

func (r *fakeSnapshotReplayReader) GetByCorrelationToken(ctx context.Context, token uuid.UUID) (*DomainEventEntry, error) {
	if r.byCorrelation == nil {
		return nil, errors.New("unexpected GetByCorrelationToken call")
	}
	return r.byCorrelation(ctx, token)
}

func newFakeSnapshotRehydrator(t *testing.T) *SnapshotRehydrator[fakeModel] {
	t.Helper()
	return newFakeSnapshotRehydratorWithCallbacks(t, fakeEmptyModel, func(snapshot SnapshotRecord) (fakeModel, error) {
		var model fakeModel
		if err := json.Unmarshal([]byte(snapshot.AggregateJSON), &model); err != nil {
			return fakeModel{}, err
		}
		return model, nil
	}, fakeApplyEvent)
}

func newFakeSnapshotRehydratorWithCallbacks(t *testing.T, empty EmptyFunc[fakeModel], decode DecodeSnapshotFunc[fakeModel], apply ApplyFunc[fakeModel]) *SnapshotRehydrator[fakeModel] {
	t.Helper()
	rehydrator, err := NewSnapshotRehydrator(empty, decode, apply)
	if err != nil {
		t.Fatalf("NewSnapshotRehydrator: %v", err)
	}
	return rehydrator
}

func fakeSnapshotAt(t *testing.T, id uuid.UUID, entries []DomainEventEntry) SnapshotRecord {
	t.Helper()
	model, err := newFakeRehydrator(t).Rehydrate(id, entries)
	if err != nil {
		t.Fatalf("build full-replay snapshot model: %v", err)
	}
	data, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("marshal fake snapshot: %v", err)
	}
	version := int64(0)
	if len(entries) > 0 {
		version = entries[len(entries)-1].Version
	}
	return SnapshotRecord{ID: id, Version: version, AggregateJSON: string(data), CreatedAt: time.Date(2026, 2, 1, 1, 2, 3, 0, time.UTC)}
}

func TestNewSnapshotRehydratorRejectsMissingCallbacks(t *testing.T) {
	decode := func(SnapshotRecord) (fakeModel, error) { return fakeModel{}, nil }
	if _, err := NewSnapshotRehydrator[fakeModel](nil, decode, fakeApplyEvent); err == nil {
		t.Fatal("NewSnapshotRehydrator accepted nil Empty")
	}
	if _, err := NewSnapshotRehydrator[fakeModel](fakeEmptyModel, nil, fakeApplyEvent); err == nil {
		t.Fatal("NewSnapshotRehydrator accepted nil DecodeSnapshot")
	}
	if _, err := NewSnapshotRehydrator[fakeModel](fakeEmptyModel, decode, nil); err == nil {
		t.Fatal("NewSnapshotRehydrator accepted nil Apply")
	}
}

func TestSnapshotRehydratorDecodesSnapshotAndSortsStrictTailCopy(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	snapshot := fakeSnapshotAt(t, id, entries[:1])
	tail := []DomainEventEntry{entries[2], entries[1]}
	before := slices.Clone(tail)
	emptyCalls := 0
	decodeCalls := 0
	rehydrator := newFakeSnapshotRehydratorWithCallbacks(t, func(id uuid.UUID) (fakeModel, error) {
		emptyCalls++
		return fakeEmptyModel(id)
	}, func(snapshot SnapshotRecord) (fakeModel, error) {
		decodeCalls++
		var model fakeModel
		return model, json.Unmarshal([]byte(snapshot.AggregateJSON), &model)
	}, fakeApplyEvent)

	got, err := rehydrator.Rehydrate(id, SnapshotReplay{Snapshot: &snapshot, Tail: tail})
	if err != nil {
		t.Fatalf("Rehydrate snapshot tail: %v", err)
	}
	want, err := newFakeRehydrator(t).Rehydrate(id, entries)
	if err != nil {
		t.Fatalf("full replay: %v", err)
	}
	if !slices.Equal(got.AppliedVersions, []int64{1, 2, 3}) || got.Name != want.Name || got.Count != want.Count || got.Status != want.Status {
		t.Errorf("snapshot model = %#v, full replay = %#v", got, want)
	}
	assertFakeModelMetadata(t, got, id, entries[2])
	if emptyCalls != 0 || decodeCalls != 1 {
		t.Errorf("Empty calls = %d, DecodeSnapshot calls = %d; want 0 and 1", emptyCalls, decodeCalls)
	}
	if !slices.Equal(tail, before) {
		t.Fatalf("Rehydrate mutated tail order: got %#v want %#v", tail, before)
	}
}

func TestSnapshotRehydratorSnapshotOnlyNeedsNeitherEmptyNorApply(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	snapshot := fakeSnapshotAt(t, id, entries[:2])
	emptyCalls := 0
	applyCalls := 0
	rehydrator := newFakeSnapshotRehydratorWithCallbacks(t, func(id uuid.UUID) (fakeModel, error) {
		emptyCalls++
		return fakeEmptyModel(id)
	}, func(snapshot SnapshotRecord) (fakeModel, error) {
		var model fakeModel
		return model, json.Unmarshal([]byte(snapshot.AggregateJSON), &model)
	}, func(state fakeModel, entry DomainEventEntry) (fakeModel, error) {
		applyCalls++
		return fakeApplyEvent(state, entry)
	})

	got, err := rehydrator.Rehydrate(id, SnapshotReplay{Snapshot: &snapshot})
	if err != nil {
		t.Fatalf("snapshot-only Rehydrate: %v", err)
	}
	if !slices.Equal(got.AppliedVersions, []int64{1, 2}) || got.Name != "aggregate" || got.Count != 7 || got.Status != "unchanged" {
		t.Errorf("snapshot-only model = %#v", got)
	}
	if emptyCalls != 0 || applyCalls != 0 {
		t.Errorf("Empty calls = %d, Apply calls = %d; want 0 and 0", emptyCalls, applyCalls)
	}
}

func TestSnapshotRehydratorWithoutSnapshotUsesFullReplayNotDecode(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	decodeCalls := 0
	rehydrator := newFakeSnapshotRehydratorWithCallbacks(t, fakeEmptyModel, func(SnapshotRecord) (fakeModel, error) {
		decodeCalls++
		return fakeModel{}, errors.New("unexpected DecodeSnapshot")
	}, fakeApplyEvent)
	got, err := rehydrator.Rehydrate(id, SnapshotReplay{Tail: entries})
	if err != nil {
		t.Fatalf("full Rehydrate: %v", err)
	}
	assertLatestFakeModel(t, got, id, entries[2])
	if decodeCalls != 0 {
		t.Fatalf("DecodeSnapshot calls = %d, want 0", decodeCalls)
	}
}

func TestSnapshotRehydratorRejectsNonStrictTailBeforeDecode(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	snapshot := fakeSnapshotAt(t, id, entries[:2])
	decodeCalls := 0
	rehydrator := newFakeSnapshotRehydratorWithCallbacks(t, fakeEmptyModel, func(SnapshotRecord) (fakeModel, error) {
		decodeCalls++
		return fakeModel{}, nil
	}, fakeApplyEvent)
	_, err := rehydrator.Rehydrate(id, SnapshotReplay{Snapshot: &snapshot, Tail: []DomainEventEntry{entries[1]}})
	if err == nil || !strings.Contains(err.Error(), "strictly later") {
		t.Fatalf("non-strict tail error = %v", err)
	}
	if decodeCalls != 0 {
		t.Fatalf("DecodeSnapshot calls = %d, want 0", decodeCalls)
	}
}

func TestSnapshotRehydratorWrapsDomainCallbackErrors(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	snapshot := fakeSnapshotAt(t, id, entries[:1])
	t.Run("Empty", func(t *testing.T) {
		callbackErr := errors.New("empty failed")
		rehydrator := newFakeSnapshotRehydratorWithCallbacks(t, func(uuid.UUID) (fakeModel, error) {
			return fakeModel{}, callbackErr
		}, func(SnapshotRecord) (fakeModel, error) { return fakeModel{}, nil }, fakeApplyEvent)
		_, err := rehydrator.Rehydrate(id, SnapshotReplay{Tail: entries})
		if !errors.Is(err, callbackErr) {
			t.Fatalf("Empty error = %v, want callback identity", err)
		}
	})
	t.Run("DecodeSnapshot", func(t *testing.T) {
		callbackErr := errors.New("decode failed")
		rehydrator := newFakeSnapshotRehydratorWithCallbacks(t, fakeEmptyModel, func(SnapshotRecord) (fakeModel, error) {
			return fakeModel{}, callbackErr
		}, fakeApplyEvent)
		_, err := rehydrator.Rehydrate(id, SnapshotReplay{Snapshot: &snapshot})
		if !errors.Is(err, callbackErr) || !strings.Contains(err.Error(), "version 1") {
			t.Fatalf("DecodeSnapshot error = %v, want callback identity and snapshot version", err)
		}
	})
	t.Run("Apply", func(t *testing.T) {
		callbackErr := errors.New("apply failed")
		rehydrator := newFakeSnapshotRehydratorWithCallbacks(t, fakeEmptyModel, func(snapshot SnapshotRecord) (fakeModel, error) {
			var model fakeModel
			return model, json.Unmarshal([]byte(snapshot.AggregateJSON), &model)
		}, func(fakeModel, DomainEventEntry) (fakeModel, error) { return fakeModel{}, callbackErr })
		_, err := rehydrator.Rehydrate(id, SnapshotReplay{Snapshot: &snapshot, Tail: entries[1:]})
		if !errors.Is(err, callbackErr) || !strings.Contains(err.Error(), "version 2") {
			t.Fatalf("Apply error = %v, want callback identity and event version", err)
		}
	})
}

func TestSnapshotAggregateModelRepositoryLatestUsesSnapshotPlusTail(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	snapshot := fakeSnapshotAt(t, id, entries[:2])
	reader := &fakeSnapshotReplayReader{latest: func(_ context.Context, gotID uuid.UUID) (SnapshotReplay, error) {
		if gotID != id {
			t.Fatalf("latest ID = %s, want %s", gotID, id)
		}
		return SnapshotReplay{Snapshot: &snapshot, Tail: []DomainEventEntry{entries[2]}}, nil
	}}
	repository := NewSnapshotAggregateModelRepository[fakeModel](reader, newFakeSnapshotRehydrator(t))
	models, err := repository.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("latest model count = %d, want 1", len(models))
	}
	assertLatestFakeModel(t, models[0], id, entries[2])
	if !slices.Equal(models[0].AppliedVersions, []int64{1, 2, 3}) {
		t.Errorf("latest applied versions = %v; raw tail was mistaken for full state", models[0].AppliedVersions)
	}
}

func TestSnapshotAggregateModelRepositoryHistoricalAndCorrelationUseResultingVersion(t *testing.T) {
	id := uuid.New()
	entries := fakeStream(id)
	snapshot := fakeSnapshotAt(t, id, entries[:2])
	repository := NewSnapshotAggregateModelRepository[fakeModel](&fakeSnapshotReplayReader{
		through: func(_ context.Context, gotID uuid.UUID, version int64) (SnapshotReplay, error) {
			if gotID != id || version != 2 {
				t.Fatalf("through lookup = (%s, %d), want (%s, 2)", gotID, version, id)
			}
			return SnapshotReplay{Snapshot: &snapshot}, nil
		},
		byCorrelation: func(_ context.Context, token uuid.UUID) (*DomainEventEntry, error) {
			if token != entries[1].CorrelationToken {
				t.Fatalf("correlation token = %s", token)
			}
			matched := entries[1]
			return &matched, nil
		},
	}, newFakeSnapshotRehydrator(t))

	historical, err := repository.GetByIDAndVersion(context.Background(), id, 2)
	if err != nil {
		t.Fatalf("historical GetByIDAndVersion: %v", err)
	}
	correlated, err := repository.GetByCorrelationToken(context.Background(), entries[1].CorrelationToken)
	if err != nil {
		t.Fatalf("GetByCorrelationToken: %v", err)
	}
	for name, model := range map[string]fakeModel{"historical": historical, "correlation": correlated} {
		if !slices.Equal(model.AppliedVersions, []int64{1, 2}) || model.Status != "unchanged" {
			t.Errorf("%s snapshot-only model = %#v", name, model)
		}
		assertFakeModelMetadata(t, model, id, entries[1])
	}
}

func TestSnapshotAggregateModelRepositoryAbsentSnapshotAndEventsIsTypedNotFound(t *testing.T) {
	id := uuid.New()
	token := uuid.New()
	repository := NewSnapshotAggregateModelRepository[fakeModel](&fakeSnapshotReplayReader{
		latest:        func(context.Context, uuid.UUID) (SnapshotReplay, error) { return SnapshotReplay{}, nil },
		through:       func(context.Context, uuid.UUID, int64) (SnapshotReplay, error) { return SnapshotReplay{}, nil },
		byCorrelation: func(context.Context, uuid.UUID) (*DomainEventEntry, error) { return nil, pgx.ErrNoRows },
	}, newFakeSnapshotRehydrator(t))
	if _, err := repository.GetByID(context.Background(), id); !errors.Is(err, ErrAggregateNotFound) {
		t.Fatalf("latest absent error = %v, want ErrAggregateNotFound", err)
	}
	_, err := repository.GetByIDAndVersion(context.Background(), id, 9)
	assertAggregateNotFound(t, err, id, 9, uuid.Nil)
	_, err = repository.GetByCorrelationToken(context.Background(), token)
	assertAggregateNotFound(t, err, uuid.Nil, 0, token)
}

func TestSnapshotAggregateModelRepositoryWrapsReaderErrors(t *testing.T) {
	readerErr := errors.New("snapshot reader failed")
	id := uuid.New()
	token := uuid.New()
	tests := []struct {
		name   string
		reader *fakeSnapshotReplayReader
		call   func(*SnapshotAggregateModelRepository[fakeModel]) error
	}{
		{name: "latest", reader: &fakeSnapshotReplayReader{latest: func(context.Context, uuid.UUID) (SnapshotReplay, error) {
			return SnapshotReplay{}, readerErr
		}}, call: func(r *SnapshotAggregateModelRepository[fakeModel]) error {
			_, err := r.GetByID(context.Background(), id)
			return err
		}},
		{name: "historical", reader: &fakeSnapshotReplayReader{through: func(context.Context, uuid.UUID, int64) (SnapshotReplay, error) {
			return SnapshotReplay{}, readerErr
		}}, call: func(r *SnapshotAggregateModelRepository[fakeModel]) error {
			_, err := r.GetByIDAndVersion(context.Background(), id, 2)
			return err
		}},
		{name: "correlation", reader: &fakeSnapshotReplayReader{byCorrelation: func(context.Context, uuid.UUID) (*DomainEventEntry, error) {
			return nil, readerErr
		}}, call: func(r *SnapshotAggregateModelRepository[fakeModel]) error {
			_, err := r.GetByCorrelationToken(context.Background(), token)
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repository := NewSnapshotAggregateModelRepository[fakeModel](tc.reader, newFakeSnapshotRehydrator(t))
			if err := tc.call(repository); !errors.Is(err, readerErr) {
				t.Fatalf("reader error = %v, want errors.Is(readerErr)", err)
			}
		})
	}
}

func TestValidateSnapshotJSONRequiresCompleteObject(t *testing.T) {
	for _, valid := range []string{`{}`, ` {"name":"aggregate","nested":{"ok":true}} `, `{"nullField":null}`} {
		if err := validateSnapshotJSON(valid); err != nil {
			t.Errorf("validateSnapshotJSON(%q): %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "{", "null", "[]", `"text"`, "42", "true", `{} {}`} {
		if err := validateSnapshotJSON(invalid); !errors.Is(err, ErrInvalidSnapshotJSON) {
			t.Errorf("validateSnapshotJSON(%q) error = %v, want ErrInvalidSnapshotJSON", invalid, err)
		}
	}
}

var (
	_ SnapshotReplayReader                                = (*SnapshotRepository)(nil)
	_ SnapshotReplayReader                                = (*fakeSnapshotReplayReader)(nil)
	_ seedworkrepository.AnemicModelRepository[fakeModel] = (*SnapshotAggregateModelRepository[fakeModel])(nil)
)
