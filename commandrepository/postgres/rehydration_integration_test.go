//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type integrationReplayModel struct {
	ID               uuid.UUID
	Version          int64
	CorrelationToken uuid.UUID
	CommandName      string
	Text             string
	Count            int64
}

func TestIntegrationAggregateModelRepositoryDomainReplay(t *testing.T) {
	pool := newIntegrationPool(t)
	ctx := context.Background()
	opts := DefaultOptions()
	opts.NamingMode = DotNetV1
	opts.SchemaName = "Commands"
	if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
		t.Fatalf("InitializeSchema: %v", err)
	}

	raw := NewFullEventSourcingRepository(pool, opts, testLogger())
	rehydrator, err := NewRehydrator(
		func(id uuid.UUID) (*integrationReplayModel, error) {
			return &integrationReplayModel{ID: id}, nil
		},
		func(state *integrationReplayModel, entry DomainEventEntry) (*integrationReplayModel, error) {
			decoder := json.NewDecoder(strings.NewReader(entry.ChangedValueObjectsJSON))
			decoder.UseNumber()
			var changed map[string]any
			if err := decoder.Decode(&changed); err != nil {
				return nil, err
			}
			if text, ok := changed["text"].(string); ok {
				state.Text = text
			}
			if number, ok := changed["count"].(json.Number); ok {
				count, parseErr := number.Int64()
				if parseErr != nil {
					return nil, parseErr
				}
				state.Count = count
			}
			state.Version = entry.Version
			state.CorrelationToken = entry.CorrelationToken
			state.CommandName = entry.CommandName
			return state, nil
		},
	)
	if err != nil {
		t.Fatalf("NewRehydrator: %v", err)
	}
	models := NewAggregateModelRepository(raw, rehydrator)
	id := uuid.New()
	secondToken := uuid.New()
	events := []*DomainEventEntry{
		{ID: id, Version: 100, CorrelationToken: uuid.New(), BoundedContext: "Chat", CommandName: "Create", SubjectName: "@BE", ChangedValueObjectsJSON: `{"text":"первый","count":1}`, Result: "Success"},
		{ID: id, Version: 200, CorrelationToken: secondToken, BoundedContext: "Chat", CommandName: "Increment", SubjectName: "@BE", ChangedValueObjectsJSON: `{"count":2}`, Result: "Success"},
		{ID: id, Version: 300, CorrelationToken: uuid.New(), BoundedContext: "Chat", CommandName: "Rename", SubjectName: "@BE", ChangedValueObjectsJSON: `{"text":"финальный 😀"}`, Result: "Success"},
	}
	for _, entry := range events {
		if err := raw.SaveEventExpected(ctx, entry, entry.Version-100); err != nil {
			t.Fatalf("SaveEventExpected(%d): %v", entry.Version, err)
		}
	}

	latest, err := models.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("latest GetByID: %v", err)
	}
	if len(latest) != 1 {
		t.Fatalf("latest models = %d, want 1", len(latest))
	}
	assertIntegrationReplayModel(t, latest[0], 300, "финальный 😀", 2, "Rename")

	historical, err := models.GetByIDAndVersion(ctx, id, 200)
	if err != nil {
		t.Fatalf("historical GetByIDAndVersion: %v", err)
	}
	assertIntegrationReplayModel(t, historical, 200, "первый", 2, "Increment")

	correlated, err := models.GetByCorrelationToken(ctx, secondToken)
	if err != nil {
		t.Fatalf("GetByCorrelationToken: %v", err)
	}
	assertIntegrationReplayModel(t, correlated, 200, "первый", 2, "Increment")

	emptyID := uuid.New()
	empty, err := models.GetByID(ctx, emptyID)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty stream = %#v, %v; want non-error empty list", empty, err)
	}
	if _, err := models.GetByIDAndVersion(ctx, emptyID, 100); !errors.Is(err, ErrAggregateNotFound) {
		t.Fatalf("missing history error = %v, want ErrAggregateNotFound", err)
	}
}

func assertIntegrationReplayModel(t *testing.T, model *integrationReplayModel, version int64, text string, count int64, command string) {
	t.Helper()
	if model.Version != version || model.Text != text || model.Count != count || model.CommandName != command {
		t.Fatalf("model = %#v, want version=%d text=%q count=%d command=%q", model, version, text, count, command)
	}
}
