//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type snapshotIntegrationModel struct {
	ID               uuid.UUID `json:"id"`
	Version          int64     `json:"version"`
	CorrelationToken uuid.UUID `json:"correlationToken"`
	CommandName      string    `json:"commandName"`
	Result           string    `json:"result"`
	CreatedAt        time.Time `json:"createdAt"`
	Name             string    `json:"name"`
	Count            int       `json:"count"`
	Status           string    `json:"status"`
	Note             string    `json:"note"`
	AppliedVersions  []int64   `json:"appliedVersions"`
}

type snapshotIntegrationChanges struct {
	Name   *string `json:"name"`
	Count  *int    `json:"count"`
	Status *string `json:"status"`
	Note   *string `json:"note"`
}

func snapshotIntegrationEmpty(id uuid.UUID) (snapshotIntegrationModel, error) {
	return snapshotIntegrationModel{ID: id, Status: "unchanged", Note: "preserve-me", AppliedVersions: []int64{}}, nil
}

func snapshotIntegrationApply(state snapshotIntegrationModel, entry DomainEventEntry) (snapshotIntegrationModel, error) {
	var changes snapshotIntegrationChanges
	if err := json.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &changes); err != nil {
		return snapshotIntegrationModel{}, err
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
	if changes.Note != nil {
		state.Note = *changes.Note
	}
	state.Version = entry.Version
	state.CorrelationToken = entry.CorrelationToken
	state.CommandName = entry.CommandName
	state.Result = entry.Result
	state.CreatedAt = entry.CreatedAt.UTC()
	state.AppliedVersions = append(state.AppliedVersions, entry.Version)
	return state, nil
}

func snapshotIntegrationDecode(snapshot SnapshotRecord) (snapshotIntegrationModel, error) {
	var model snapshotIntegrationModel
	if err := json.Unmarshal([]byte(snapshot.AggregateJSON), &model); err != nil {
		return snapshotIntegrationModel{}, fmt.Errorf("decode integration aggregate: %w", err)
	}
	return model, nil
}

func newSnapshotIntegrationRehydrator(t *testing.T) *SnapshotRehydrator[snapshotIntegrationModel] {
	t.Helper()
	rehydrator, err := NewSnapshotRehydrator(snapshotIntegrationEmpty, snapshotIntegrationDecode, snapshotIntegrationApply)
	if err != nil {
		t.Fatalf("NewSnapshotRehydrator: %v", err)
	}
	return rehydrator
}

func newFullSnapshotIntegrationRehydrator(t *testing.T) *Rehydrator[snapshotIntegrationModel] {
	t.Helper()
	rehydrator, err := NewRehydrator(snapshotIntegrationEmpty, snapshotIntegrationApply)
	if err != nil {
		t.Fatalf("NewRehydrator: %v", err)
	}
	return rehydrator
}

func snapshotIntegrationEvent(id uuid.UUID, version int64) *DomainEventEntry {
	changes := map[int64]string{
		1: `{"name":"aggregate","count":1}`,
		2: `{"count":7}`,
		3: `{"status":"active"}`,
		4: `{}`,
		5: `{"name":"renamed"}`,
	}
	changed, ok := changes[version]
	if !ok {
		changed = `{"count":9}`
	}
	return &DomainEventEntry{
		ID:                      id,
		Version:                 version,
		CorrelationToken:        uuid.New(),
		BoundedContext:          "SnapshotIntegration",
		CommandName:             fmt.Sprintf("Change%d", version),
		SubjectName:             "integration",
		ChangedValueObjectsJSON: changed,
		Result:                  fmt.Sprintf("result-%d", version),
		CreatedAt:               time.Date(2026, 3, 1, int(version), 2, 3, 0, time.UTC),
	}
}

func snapshotIntegrationJSON(t *testing.T, model snapshotIntegrationModel) string {
	t.Helper()
	data, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("marshal full aggregate state: %v", err)
	}
	return string(data)
}

func TestIntegrationSnapshotAfterNRehydrationAtomicityAndConformance(t *testing.T) {
	for _, tc := range integrationNamingCases() {
		t.Run(tc.name, func(t *testing.T) {
			pool := newIntegrationPool(t)
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()

			opts := DefaultOptions()
			opts.Strategy = commandrepository.SnapshotAfterN
			opts.SnapshotInterval = 2
			opts.NamingMode = tc.mode
			opts.SchemaName = tc.schema
			if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
				t.Fatalf("InitializeSchema: %v", err)
			}
			raw := NewSnapshotRepository(pool, opts, testLogger())
			fullRaw := NewFullEventSourcingRepository(pool, opts, testLogger())
			models := NewSnapshotAggregateModelRepository[snapshotIntegrationModel](raw, newSnapshotIntegrationRehydrator(t))
			fullModels := NewAggregateModelRepository[snapshotIntegrationModel](fullRaw, newFullSnapshotIntegrationRehydrator(t))

			t.Run("events one through five and snapshots two and four", func(t *testing.T) {
				id := uuid.New()
				state, err := snapshotIntegrationEmpty(id)
				if err != nil {
					t.Fatalf("Empty: %v", err)
				}
				entries := make([]*DomainEventEntry, 0, 5)
				for version := int64(1); version <= 5; version++ {
					entry := snapshotIntegrationEvent(id, version)
					next, err := snapshotIntegrationApply(state, *entry)
					if err != nil {
						t.Fatalf("apply before append %d: %v", version, err)
					}
					if err := raw.SaveEventWithStateExpected(ctx, entry, version-1, snapshotIntegrationJSON(t, next)); err != nil {
						t.Fatalf("SaveEventWithStateExpected version %d: %v", version, err)
					}
					state = next
					entries = append(entries, entry)
				}
				assertSnapshotIntegrationCount(t, ctx, raw, id, 5)
				snapshots := listSnapshotIntegrationRecords(t, ctx, pool, opts, id)
				if len(snapshots) != 2 || snapshots[0].Version != 2 || snapshots[1].Version != 4 {
					t.Fatalf("snapshots = %#v, want versions [2 4]", snapshots)
				}
				for _, snapshot := range snapshots {
					if snapshot.ID != id || snapshot.CreatedAt.IsZero() || snapshot.CreatedAt.Location() != time.UTC {
						t.Errorf("snapshot metadata = %#v, want matching ID and non-zero UTC CreatedAt", snapshot)
					}
					if err := validateSnapshotJSON(snapshot.AggregateJSON); err != nil {
						t.Errorf("stored snapshot %d is not a full JSON object: %v", snapshot.Version, err)
					}
				}

				rawTail, err := raw.GetByID(ctx, id)
				if err != nil {
					t.Fatalf("raw GetByID tail: %v", err)
				}
				assertEventVersions(t, rawTail, 5)

				latest, err := models.GetByID(ctx, id)
				if err != nil {
					t.Fatalf("snapshot latest: %v", err)
				}
				fullLatest, err := fullModels.GetByID(ctx, id)
				if err != nil {
					t.Fatalf("full latest: %v", err)
				}
				assertSnapshotIntegrationModelListsEqual(t, latest, fullLatest)
				if latest[0].Name != "renamed" || latest[0].Count != 7 || latest[0].Status != "active" || latest[0].Note != "preserve-me" {
					t.Errorf("latest lost unchanged fields: %#v", latest[0])
				}

				for version := int64(1); version <= 5; version++ {
					got, err := models.GetByIDAndVersion(ctx, id, version)
					if err != nil {
						t.Fatalf("snapshot historical version %d: %v", version, err)
					}
					want, err := fullModels.GetByIDAndVersion(ctx, id, version)
					if err != nil {
						t.Fatalf("full historical version %d: %v", version, err)
					}
					assertSnapshotIntegrationModelsEqual(t, got, want)
					if got.Note != "preserve-me" || got.AppliedVersions[len(got.AppliedVersions)-1] != version {
						t.Errorf("historical version %d lost state or replayed wrong tail: %#v", version, got)
					}
				}

				for _, index := range []int{1, 2, 4} { // snapshot-only v2/v4 and tail v3/v5 paths
					token := entries[index].CorrelationToken
					got, err := models.GetByCorrelationToken(ctx, token)
					if err != nil {
						t.Fatalf("snapshot correlation version %d: %v", entries[index].Version, err)
					}
					want, err := fullModels.GetByCorrelationToken(ctx, token)
					if err != nil {
						t.Fatalf("full correlation version %d: %v", entries[index].Version, err)
					}
					assertSnapshotIntegrationModelsEqual(t, got, want)
				}
			})

			t.Run("snapshot-only and typed absence", func(t *testing.T) {
				id := uuid.New()
				state, _ := snapshotIntegrationEmpty(id)
				state.Version = 40
				state.Name = "snapshot only"
				state.Count = 40
				state.AppliedVersions = []int64{10, 20, 40}
				if err := raw.SaveSnapshot(ctx, id, 40, snapshotIntegrationJSON(t, state)); err != nil {
					t.Fatalf("SaveSnapshot snapshot-only: %v", err)
				}
				latest, err := models.GetByID(ctx, id)
				if err != nil || len(latest) != 1 {
					t.Fatalf("snapshot-only latest = %#v, %v", latest, err)
				}
				assertSnapshotIntegrationModelsEqual(t, latest[0], state)
				historical, err := models.GetByIDAndVersion(ctx, id, 40)
				if err != nil {
					t.Fatalf("snapshot-only historical: %v", err)
				}
				assertSnapshotIntegrationModelsEqual(t, historical, state)
				_, err = models.GetByIDAndVersion(ctx, id, 39)
				assertAggregateNotFound(t, err, id, 39, uuid.Nil)

				absent := uuid.New()
				if _, err := models.GetByID(ctx, absent); !errors.Is(err, ErrAggregateNotFound) {
					t.Fatalf("absent latest error = %v, want ErrAggregateNotFound", err)
				}
				_, err = models.GetByIDAndVersion(ctx, absent, 5)
				assertAggregateNotFound(t, err, absent, 5, uuid.Nil)
				token := uuid.New()
				_, err = models.GetByCorrelationToken(ctx, token)
				assertAggregateNotFound(t, err, uuid.Nil, 0, token)
			})

			t.Run("legacy missing state and invalid Nth state roll back", func(t *testing.T) {
				id := uuid.New()
				first := snapshotIntegrationEvent(id, 1)
				if err := raw.SaveEventExpected(ctx, first, 0); err != nil {
					t.Fatalf("non-Nth legacy SaveEventExpected: %v", err)
				}
				state, _ := snapshotIntegrationEmpty(id)
				state, err := snapshotIntegrationApply(state, *first)
				if err != nil {
					t.Fatalf("apply first: %v", err)
				}
				second := snapshotIntegrationEvent(id, 2)
				secondState, err := snapshotIntegrationApply(state, *second)
				if err != nil {
					t.Fatalf("apply second: %v", err)
				}
				err = raw.SaveEventExpected(ctx, second, 1)
				if !errors.Is(err, ErrSnapshotStateRequired) {
					t.Fatalf("Nth legacy append error = %v, want ErrSnapshotStateRequired", err)
				}
				var required *SnapshotStateRequiredError
				if !errors.As(err, &required) || required.ID != id || required.Version != 2 {
					t.Errorf("SnapshotStateRequiredError = %#v", required)
				}
				assertSnapshotIntegrationCount(t, ctx, raw, id, 1)
				assertSnapshotIntegrationVersions(t, ctx, pool, opts, id)

				if err := raw.SaveEventWithStateExpected(ctx, second, 1, snapshotIntegrationJSON(t, secondState)); err != nil {
					t.Fatalf("retry Nth append with state: %v", err)
				}
				state = secondState
				third := snapshotIntegrationEvent(id, 3)
				thirdState, _ := snapshotIntegrationApply(state, *third)
				if err := raw.SaveEventWithStateExpected(ctx, third, 2, snapshotIntegrationJSON(t, thirdState)); err != nil {
					t.Fatalf("non-Nth append: %v", err)
				}
				fourth := snapshotIntegrationEvent(id, 4)
				if err := raw.SaveEventWithStateExpected(ctx, fourth, 3, `{"broken":`); !errors.Is(err, ErrInvalidSnapshotJSON) {
					t.Fatalf("invalid Nth state error = %v, want ErrInvalidSnapshotJSON", err)
				}
				assertSnapshotIntegrationCount(t, ctx, raw, id, 3)
				assertSnapshotIntegrationVersions(t, ctx, pool, opts, id, 2)
				if _, err := raw.GetByIDAndVersion(ctx, id, 4); !errors.Is(err, pgx.ErrNoRows) {
					t.Fatalf("rolled-back event 4 lookup error = %v, want pgx.ErrNoRows", err)
				}
				fourthState, _ := snapshotIntegrationApply(thirdState, *fourth)
				if err := raw.SaveEventWithStateExpected(ctx, fourth, 3, snapshotIntegrationJSON(t, fourthState)); err != nil {
					t.Fatalf("retry after invalid-state rollback: %v", err)
				}
				assertSnapshotIntegrationCount(t, ctx, raw, id, 4)
				assertSnapshotIntegrationVersions(t, ctx, pool, opts, id, 2, 4)
			})

			t.Run("explicit snapshot idempotence conflict and invalid JSON", func(t *testing.T) {
				id := uuid.New()
				state, _ := snapshotIntegrationEmpty(id)
				state.Version = 8
				state.Name = "original"
				state.Count = 8
				state.AppliedVersions = []int64{8}
				payload := snapshotIntegrationJSON(t, state)
				if err := raw.SaveSnapshot(ctx, id, 8, payload); err != nil {
					t.Fatalf("first SaveSnapshot: %v", err)
				}
				before, err := raw.GetLatestSnapshot(ctx, id)
				if err != nil || before == nil {
					t.Fatalf("GetLatestSnapshot = %#v, %v", before, err)
				}
				if err := raw.SaveSnapshot(ctx, id, 8, "  "+payload+"\n"); err != nil {
					t.Fatalf("idempotent SaveSnapshot: %v", err)
				}
				after, err := raw.GetLatestSnapshot(ctx, id)
				if err != nil {
					t.Fatalf("GetLatestSnapshot after retry: %v", err)
				}
				if !after.CreatedAt.Equal(before.CreatedAt) || after.CreatedAt.Location() != time.UTC {
					t.Errorf("idempotent retry changed CreatedAt: before %v after %v", before.CreatedAt, after.CreatedAt)
				}
				state.Count = 9
				err = raw.SaveSnapshot(ctx, id, 8, snapshotIntegrationJSON(t, state))
				if !errors.Is(err, ErrSnapshotConflict) {
					t.Fatalf("different payload error = %v, want ErrSnapshotConflict", err)
				}
				var conflict *SnapshotConflictError
				if !errors.As(err, &conflict) || conflict.ID != id || conflict.Version != 8 {
					t.Errorf("SnapshotConflictError = %#v", conflict)
				}
				unchanged, err := raw.GetLatestSnapshot(ctx, id)
				if err != nil {
					t.Fatalf("read conflict snapshot: %v", err)
				}
				decoded, err := snapshotIntegrationDecode(*unchanged)
				if err != nil || decoded.Count != 8 || decoded.Name != "original" {
					t.Errorf("conflicting payload overwrote snapshot: model %#v, decode error %v", decoded, err)
				}
				for i, invalid := range []string{"{", "null", "[]", `"scalar"`, "42"} {
					if err := raw.SaveSnapshot(ctx, id, int64(100+i), invalid); !errors.Is(err, ErrInvalidSnapshotJSON) {
						t.Errorf("SaveSnapshot invalid %q error = %v", invalid, err)
					}
				}
				assertSnapshotIntegrationVersions(t, ctx, pool, opts, id, 8)
			})

			t.Run("concurrent expected version has one winner and one snapshot", func(t *testing.T) {
				id := uuid.New()
				first := snapshotIntegrationEvent(id, 1)
				empty, _ := snapshotIntegrationEmpty(id)
				firstState, _ := snapshotIntegrationApply(empty, *first)
				if err := raw.SaveEventWithStateExpected(ctx, first, 0, snapshotIntegrationJSON(t, firstState)); err != nil {
					t.Fatalf("seed concurrent stream: %v", err)
				}
				contenders := []*DomainEventEntry{snapshotIntegrationEvent(id, 2), snapshotIntegrationEvent(id, 2)}
				states := make([]string, len(contenders))
				for i, entry := range contenders {
					entry.Result = fmt.Sprintf("contender-%d", i)
					state, err := snapshotIntegrationApply(firstState, *entry)
					if err != nil {
						t.Fatalf("apply contender: %v", err)
					}
					states[i] = snapshotIntegrationJSON(t, state)
				}
				start := make(chan struct{})
				results := make(chan error, len(contenders))
				for i := range contenders {
					go func() {
						<-start
						results <- raw.SaveEventWithStateExpected(ctx, contenders[i], 1, states[i])
					}()
				}
				close(start)
				successes := 0
				conflicts := 0
				for range contenders {
					select {
					case err := <-results:
						switch {
						case err == nil:
							successes++
						case errors.Is(err, ErrVersionConflict):
							conflicts++
						default:
							t.Fatalf("concurrent append error = %v", err)
						}
					case <-ctx.Done():
						t.Fatalf("concurrent append timeout: %v", ctx.Err())
					}
				}
				if successes != 1 || conflicts != 1 {
					t.Fatalf("concurrent outcomes successes=%d conflicts=%d, want 1 and 1", successes, conflicts)
				}
				assertSnapshotIntegrationCount(t, ctx, raw, id, 2)
				assertSnapshotIntegrationVersions(t, ctx, pool, opts, id, 2)
			})
		})
	}
}

func listSnapshotIntegrationRecords(t *testing.T, ctx context.Context, pool *pgxpool.Pool, opts Options, id uuid.UUID) []SnapshotRecord {
	t.Helper()
	names, err := opts.eventStoreNames()
	if err != nil {
		t.Fatalf("eventStoreNames: %v", err)
	}
	query := fmt.Sprintf(`SELECT %s, %s, %s, %s FROM %s WHERE %s = $1 ORDER BY %s`,
		names.id, names.version, names.aggregateJSON, names.createdAt, names.snapshots, names.id, names.version)
	rows, err := pool.Query(ctx, query, id)
	if err != nil {
		t.Fatalf("list snapshots: %v", err)
	}
	defer rows.Close()
	var records []SnapshotRecord
	for rows.Next() {
		var record SnapshotRecord
		if err := rows.Scan(&record.ID, &record.Version, &record.AggregateJSON, &record.CreatedAt); err != nil {
			t.Fatalf("scan snapshot: %v", err)
		}
		record.CreatedAt = record.CreatedAt.UTC()
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate snapshots: %v", err)
	}
	return records
}

func assertSnapshotIntegrationVersions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, opts Options, id uuid.UUID, want ...int64) {
	t.Helper()
	records := listSnapshotIntegrationRecords(t, ctx, pool, opts, id)
	got := make([]int64, len(records))
	for i := range records {
		got[i] = records[i].Version
	}
	if len(got) != len(want) {
		t.Fatalf("snapshot versions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("snapshot versions = %v, want %v", got, want)
		}
	}
}

func assertSnapshotIntegrationCount(t *testing.T, ctx context.Context, repo *SnapshotRepository, id uuid.UUID, want int) {
	t.Helper()
	got, err := repo.GetEventCount(ctx, id)
	if err != nil || got != want {
		t.Fatalf("event count = %d, %v; want %d", got, err, want)
	}
}

func assertSnapshotIntegrationModelListsEqual(t *testing.T, got, want []snapshotIntegrationModel) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot latest models differ from full replay\n got: %#v\nwant: %#v", got, want)
	}
}

func assertSnapshotIntegrationModelsEqual(t *testing.T, got, want snapshotIntegrationModel) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot model differs from full replay\n got: %#v\nwant: %#v", got, want)
	}
}
