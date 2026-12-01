//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestIntegrationStateOnlyFullStateLifecycleAndErrors(t *testing.T) {
	for _, tc := range integrationNamingCases() {
		t.Run(tc.name, func(t *testing.T) {
			pool := newIntegrationPool(t)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()

			opts := DefaultOptions()
			opts.NamingMode = tc.mode
			opts.SchemaName = tc.schema
			if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
				t.Fatalf("InitializeSchema: %v", err)
			}
			repo := NewStateOnlyRepository(pool, opts, testLogger())
			id := uuid.New()
			initialJSON := fmt.Sprintf(`{"id":%q,"displayName":"initial","unchanged":{"nested":"keep","count":7},"large":9223372036854775807}`, id)
			initial := &AggregateStateEntry{
				ID:            id,
				Version:       10,
				AggregateJSON: initialJSON,
				UpdatedAt:     time.Date(2020, 1, 2, 3, 4, 5, 0, time.FixedZone("input", 3*60*60)),
			}
			if err := repo.SaveState(ctx, initial, 0); err != nil {
				t.Fatalf("SaveState create: %v", err)
			}
			assertStateTimestampUTC(t, "created input", initial.UpdatedAt)
			created := loadStateOnlyForTest(t, ctx, repo, id)
			if created.Version != 10 {
				t.Fatalf("created version = %d, want 10", created.Version)
			}
			assertStateJSONEqual(t, created.AggregateJSON, initialJSON)
			assertStateTimestampUTC(t, "created state", created.UpdatedAt)

			updatedJSON := fmt.Sprintf(`{"id":%q,"displayName":"updated","unchanged":{"nested":"keep","count":7},"large":9223372036854775807,"added":"new value"}`, id)
			updated := &AggregateStateEntry{ID: id, Version: 20, AggregateJSON: updatedJSON}
			if err := repo.SaveState(ctx, updated, 10); err != nil {
				t.Fatalf("SaveState update: %v", err)
			}
			assertStateTimestampUTC(t, "updated input", updated.UpdatedAt)
			current := loadStateOnlyForTest(t, ctx, repo, id)
			if current.Version != 20 {
				t.Fatalf("updated version = %d, want 20", current.Version)
			}
			assertStateJSONEqual(t, current.AggregateJSON, updatedJSON)
			if !current.UpdatedAt.After(created.UpdatedAt) {
				t.Errorf("UpdatedAt did not advance: created=%v updated=%v", created.UpdatedAt, current.UpdatedAt)
			}

			stale := &AggregateStateEntry{ID: id, Version: 30, AggregateJSON: `{"displayName":"stale","unchanged":{"nested":"lost"}}`}
			err := repo.SaveState(ctx, stale, 10)
			assertStateVersionConflict(t, err, id, 10, 20)
			assertStateJSONEqual(t, loadStateOnlyForTest(t, ctx, repo, id).AggregateJSON, updatedJSON)

			sameVersion := &AggregateStateEntry{ID: id, Version: 20, AggregateJSON: `{"displayName":"same version overwrite"}`}
			if err := repo.SaveState(ctx, sameVersion, 20); !errors.Is(err, ErrStateVersionNotAdvanced) {
				t.Fatalf("same-version SaveState error = %v, want ErrStateVersionNotAdvanced", err)
			}
			assertStateJSONEqual(t, loadStateOnlyForTest(t, ctx, repo, id).AggregateJSON, updatedJSON)

			malformed := &AggregateStateEntry{ID: id, Version: 30, AggregateJSON: `{"displayName":`}
			if err := repo.SaveState(ctx, malformed, 20); !errors.Is(err, ErrInvalidState) {
				t.Fatalf("malformed SaveState error = %v, want ErrInvalidState", err)
			}
			assertStateJSONEqual(t, loadStateOnlyForTest(t, ctx, repo, id).AggregateJSON, updatedJSON)

			missingID := uuid.New()
			missing, err := repo.LoadState(ctx, missingID)
			if missing != nil || !errors.Is(err, ErrStateNotFound) {
				t.Fatalf("LoadState missing = %#v, %v; want nil, ErrStateNotFound", missing, err)
			}
			var notFound *StateNotFoundError
			if !errors.As(err, &notFound) || notFound.ID != missingID {
				t.Fatalf("LoadState missing typed error = %#v", notFound)
			}
			absentCreate := &AggregateStateEntry{ID: missingID, Version: 5, AggregateJSON: `{}`}
			assertStateVersionConflict(t, repo.SaveState(ctx, absentCreate, 4), missingID, 4, 0)
			if _, err := repo.LoadState(ctx, missingID); !errors.Is(err, ErrStateNotFound) {
				t.Fatalf("failed create persisted state: %v", err)
			}

			legacyID := uuid.New()
			names, err := opts.eventStoreNames()
			if err != nil {
				t.Fatalf("eventStoreNames: %v", err)
			}
			legacyQuery := fmt.Sprintf(`INSERT INTO %s (%s, %s, %s, %s) VALUES ($1, $2, $3::jsonb, $4)`,
				names.aggregateStates, names.id, names.version, names.aggregateJSON, names.updatedAt)
			legacyTimestamp := time.Date(2024, 2, 3, 4, 5, 6, 0, time.FixedZone("legacy", 3*60*60))
			if _, err := pool.Exec(ctx, legacyQuery, legacyID, int64(7), `{"displayName":"legacy diff only"}`, legacyTimestamp); err != nil {
				t.Fatalf("insert legacy diff row: %v", err)
			}
			legacy, err := repo.LoadState(ctx, legacyID)
			if legacy != nil || !errors.Is(err, ErrInvalidState) {
				t.Fatalf("LoadState legacy diff = %#v, %v; want nil, ErrInvalidState", legacy, err)
			}
			var invalid *InvalidStateError
			if !errors.As(err, &invalid) || invalid.ID != legacyID || invalid.Version != 7 {
				t.Fatalf("legacy diff typed error = %#v", invalid)
			}

			assertStateOnlyHistoryUnsupported(t, ctx, repo, id)
			assertStateOnlyRowCount(t, ctx, pool, names, id, 1)
		})
	}
}

func TestIntegrationStateOnlyConcurrentExpectedVersionHasOneWinner(t *testing.T) {
	for _, tc := range integrationNamingCases() {
		t.Run(tc.name, func(t *testing.T) {
			pool := newIntegrationPool(t)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			opts := DefaultOptions()
			opts.NamingMode = tc.mode
			opts.SchemaName = tc.schema
			if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
				t.Fatalf("InitializeSchema: %v", err)
			}
			repo := NewStateOnlyRepository(pool, opts, testLogger())
			id := uuid.New()
			if err := repo.SaveState(ctx, &AggregateStateEntry{
				ID: id, Version: 10, AggregateJSON: `{"owner":"initial","unchanged":{"keep":true}}`,
			}, 0); err != nil {
				t.Fatalf("SaveState initial: %v", err)
			}

			contenders := []*AggregateStateEntry{
				{ID: id, Version: 20, AggregateJSON: `{"owner":"first","unchanged":{"keep":true}}`},
				{ID: id, Version: 30, AggregateJSON: `{"owner":"second","unchanged":{"keep":true}}`},
			}
			start := make(chan struct{})
			type saveResult struct {
				index int
				err   error
			}
			results := make(chan saveResult, len(contenders))
			for i, entry := range contenders {
				go func() {
					<-start
					results <- saveResult{index: i, err: repo.SaveState(ctx, entry, 10)}
				}()
			}
			close(start)

			winner := -1
			var conflict *VersionConflictError
			for range contenders {
				select {
				case result := <-results:
					if result.err == nil {
						if winner != -1 {
							t.Fatal("both concurrent expected-version state saves succeeded")
						}
						winner = result.index
						continue
					}
					if !errors.Is(result.err, ErrVersionConflict) {
						t.Fatalf("concurrent SaveState error = %T %v, want ErrVersionConflict", result.err, result.err)
					}
					if !errors.As(result.err, &conflict) {
						t.Fatalf("concurrent SaveState error = %T %v, want VersionConflictError", result.err, result.err)
					}
				case <-ctx.Done():
					t.Fatalf("concurrent SaveState did not finish: %v", ctx.Err())
				}
			}
			if winner == -1 || conflict == nil {
				t.Fatalf("race outcome winner=%d conflict=%#v, want one winner and one conflict", winner, conflict)
			}
			winningEntry := contenders[winner]
			if conflict.ID != id || conflict.ExpectedVersion != 10 || conflict.ActualVersion != winningEntry.Version {
				t.Errorf("conflict = %#v, winning version = %d", conflict, winningEntry.Version)
			}
			current := loadStateOnlyForTest(t, ctx, repo, id)
			if current.Version != winningEntry.Version {
				t.Errorf("persisted version = %d, want winner %d", current.Version, winningEntry.Version)
			}
			assertStateJSONEqual(t, current.AggregateJSON, winningEntry.AggregateJSON)
		})
	}
}

func loadStateOnlyForTest(t *testing.T, ctx context.Context, repo *StateOnlyRepository, id uuid.UUID) *AggregateStateEntry {
	t.Helper()
	state, err := repo.LoadState(ctx, id)
	if err != nil {
		t.Fatalf("LoadState(%s): %v", id, err)
	}
	if state == nil || state.ID != id {
		t.Fatalf("LoadState(%s) = %#v", id, state)
	}
	return state
}

func assertStateTimestampUTC(t *testing.T, label string, value time.Time) {
	t.Helper()
	if value.IsZero() || value.Location() != time.UTC {
		t.Errorf("%s UpdatedAt = %v (%v), want non-zero UTC", label, value, value.Location())
	}
}

func assertStateVersionConflict(t *testing.T, err error, id uuid.UUID, expected, actual int64) {
	t.Helper()
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("error = %T %v, want ErrVersionConflict", err, err)
	}
	var conflict *VersionConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("error = %T %v, want VersionConflictError", err, err)
	}
	if conflict.ID != id || conflict.ExpectedVersion != expected || conflict.ActualVersion != actual {
		t.Errorf("conflict = %#v, want id=%s expected=%d actual=%d", conflict, id, expected, actual)
	}
}

func assertStateOnlyHistoryUnsupported(t *testing.T, ctx context.Context, repo *StateOnlyRepository, id uuid.UUID) {
	t.Helper()
	calls := []struct {
		name string
		call func() error
	}{
		{name: "GetByID", call: func() error { _, err := repo.GetByID(ctx, id); return err }},
		{name: "GetByIDAndVersion", call: func() error { _, err := repo.GetByIDAndVersion(ctx, id, 20); return err }},
		{name: "GetByCorrelationToken", call: func() error { _, err := repo.GetByCorrelationToken(ctx, uuid.New()); return err }},
		{name: "SaveSnapshot", call: func() error { return repo.SaveSnapshot(ctx, id, 20, `{}`) }},
		{name: "GetEventCount", call: func() error { _, err := repo.GetEventCount(ctx, id); return err }},
		{name: "SaveEvent", call: func() error {
			return repo.SaveEvent(ctx, &DomainEventEntry{ID: id, Version: 999, ChangedValueObjectsJSON: `{"displayName":"must not be written"}`})
		}},
	}
	for _, tc := range calls {
		t.Run("unsupported/"+tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, ErrUnsupported) {
				t.Errorf("error = %T %v, want ErrUnsupported", err, err)
			}
		})
	}
}

func assertStateOnlyRowCount(t *testing.T, ctx context.Context, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, names eventStoreNames, id uuid.UUID, want int) {
	t.Helper()
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = $1`, names.aggregateStates, names.id)
	var got int
	if err := pool.QueryRow(ctx, query, id).Scan(&got); err != nil {
		t.Fatalf("count aggregate states: %v", err)
	}
	if got != want {
		t.Errorf("aggregate state row count = %d, want %d", got, want)
	}
}
