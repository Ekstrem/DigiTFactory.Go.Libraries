package tacticalpatterns

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
)

type anemicModelTestKey struct {
	id            uuid.UUID
	version       int64
	correlationID uuid.UUID
}

func (k *anemicModelTestKey) ID() uuid.UUID               { return k.id }
func (k *anemicModelTestKey) Version() int64              { return k.version }
func (k *anemicModelTestKey) CorrelationToken() uuid.UUID { return k.correlationID }

func TestNewBaseAnemicModelCheckedRejectsNilKey(t *testing.T) {
	var typedNilKey *anemicModelTestKey
	for name, key := range map[string]characteristics.ComplexKey{
		"nil interface": nil,
		"typed nil":     typedNilKey,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewBaseAnemicModelChecked(key, nil); err == nil {
				t.Fatal("NewBaseAnemicModelChecked() error = nil, want explicit validation error")
			}
		})
	}
}

func TestNewBaseAnemicModelCheckedPreservesKey(t *testing.T) {
	id := uuid.New()
	token := uuid.New()
	key := characteristics.NewComplexKey(id, 23, token)
	model, err := NewBaseAnemicModelChecked(key, map[string]any{"name": "order"})
	if err != nil {
		t.Fatalf("NewBaseAnemicModelChecked() error = %v, want nil", err)
	}
	if model.ID() != id || model.Version() != 23 || model.CorrelationToken() != token {
		t.Fatalf("model key data = (%v, %d, %v), want (%v, 23, %v)", model.ID(), model.Version(), model.CorrelationToken(), id, token)
	}
}

func TestNewBaseAnemicModelWithCommandMetadataPreservesNames(t *testing.T) {
	key := characteristics.NewComplexKey(uuid.New(), 29, uuid.New())
	model := NewBaseAnemicModelWithCommandMetadata(
		key,
		map[string]any{"name": "order"},
		"RenameOrder",
		"Order",
	)
	if model.CommandName() != "RenameOrder" {
		t.Errorf("CommandName() = %q, want RenameOrder", model.CommandName())
	}
	if model.SubjectName() != "Order" {
		t.Errorf("SubjectName() = %q, want Order", model.SubjectName())
	}
}

func TestNewBaseAnemicModelNilKeyLegacyIsSafe(t *testing.T) {
	var typedNilKey *anemicModelTestKey
	for name, key := range map[string]characteristics.ComplexKey{
		"nil interface": nil,
		"typed nil":     typedNilKey,
	} {
		t.Run(name, func(t *testing.T) {
			model := NewBaseAnemicModel(key, nil)
			if model.ID() != uuid.Nil || model.Version() != 0 || model.CorrelationToken() != uuid.Nil {
				t.Fatalf("nil-key model contains key data: %#v", model)
			}
			if got := model.GetValueObjects(); got == nil || len(got) != 0 {
				t.Fatalf("nil-key model value objects = %#v, want non-nil empty map", got)
			}
		})
	}
}

func TestNewBaseAnemicModelDefensivelyCopiesValueObjects(t *testing.T) {
	id := uuid.New()
	token := uuid.New()
	key := characteristics.NewComplexKey(id, 17, token)
	input := map[string]any{"name": "original", "count": 1}
	model := NewBaseAnemicModel(key, input)

	if model.ID() != id || model.Version() != 17 || model.CorrelationToken() != token {
		t.Fatalf("model key data = (%v, %d, %v), want (%v, 17, %v)", model.ID(), model.Version(), model.CorrelationToken(), id, token)
	}
	input["name"] = "mutated"
	input["added"] = true
	delete(input, "count")
	want := map[string]any{"name": "original", "count": 1}
	if got := model.GetValueObjects(); !reflect.DeepEqual(got, want) {
		t.Fatalf("model value objects after input mutation = %#v, want %#v", got, want)
	}

	returned := model.GetValueObjects()
	returned["name"] = "changed through accessor"
	returned["extra"] = "value"
	if got := model.GetValueObjects(); !reflect.DeepEqual(got, want) {
		t.Fatalf("model value objects after GetValueObjects mutation = %#v, want %#v", got, want)
	}

	invariants := model.Invariants()
	delete(invariants, "name")
	if got := model.Invariants(); !reflect.DeepEqual(got, want) {
		t.Fatalf("model invariants after accessor mutation = %#v, want %#v", got, want)
	}
}
