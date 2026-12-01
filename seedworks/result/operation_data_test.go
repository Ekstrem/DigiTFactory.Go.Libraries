package result

import (
	"reflect"
	"testing"

	"github.com/google/uuid"
)

type operationDataTestModel struct {
	valueObjects map[string]any
}

func (m operationDataTestModel) ID() uuid.UUID                   { return uuid.Nil }
func (m operationDataTestModel) Version() int64                  { return 0 }
func (m operationDataTestModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m operationDataTestModel) CommandName() string             { return "test" }
func (m operationDataTestModel) SubjectName() string             { return "test" }
func (m operationDataTestModel) GetValueObjects() map[string]any { return m.valueObjects }

type operationDataTestValue struct {
	Number int
	Text   string
}

type operationDataTestSemanticValue struct {
	ID       string
	Revision int
}

func (v operationDataTestSemanticValue) Equal(other any) bool {
	otherValue, ok := other.(operationDataTestSemanticValue)
	return ok && v.ID == otherValue.ID
}

type operationDataTestPointerEqualValue struct {
	ID       string
	Revision int
}

func (v *operationDataTestPointerEqualValue) Equal(other any) bool {
	otherValue, ok := other.(*operationDataTestPointerEqualValue)
	return ok && v.ID == otherValue.ID
}

func TestOperationDataGetChangedValueObjects(t *testing.T) {
	equalPointerAggregate := &operationDataTestValue{Number: 1, Text: "same"}
	equalPointerModel := &operationDataTestValue{Number: 1, Text: "same"}
	changedPointerModel := &operationDataTestValue{Number: 2, Text: "changed"}
	var aggregateTypedNil *operationDataTestPointerEqualValue
	var modelTypedNil *operationDataTestPointerEqualValue
	typedNilModel := &operationDataTestPointerEqualValue{ID: "new"}

	tests := []struct {
		name      string
		aggregate map[string]any
		model     map[string]any
		want      map[string]any
	}{
		{
			name: "unchanged scalars and structs",
			aggregate: map[string]any{
				"string": "same",
				"int":    7,
				"struct": operationDataTestValue{Number: 1, Text: "same"},
			},
			model: map[string]any{
				"string": "same",
				"int":    7,
				"struct": operationDataTestValue{Number: 1, Text: "same"},
			},
			want: map[string]any{},
		},
		{
			name: "changed scalars and structs",
			aggregate: map[string]any{
				"string": "before",
				"int":    7,
				"struct": operationDataTestValue{Number: 1, Text: "before"},
			},
			model: map[string]any{
				"string": "after",
				"int":    8,
				"struct": operationDataTestValue{Number: 2, Text: "after"},
			},
			want: map[string]any{
				"string": "after",
				"int":    8,
				"struct": operationDataTestValue{Number: 2, Text: "after"},
			},
		},
		{
			name:      "equal distinct pointers",
			aggregate: map[string]any{"value": equalPointerAggregate},
			model:     map[string]any{"value": equalPointerModel},
			want:      map[string]any{},
		},
		{
			name:      "changed pointers",
			aggregate: map[string]any{"value": equalPointerAggregate},
			model:     map[string]any{"value": changedPointerModel},
			want:      map[string]any{"value": changedPointerModel},
		},
		{
			name: "equal maps and slices",
			aggregate: map[string]any{
				"map":   map[string]int{"one": 1, "two": 2},
				"slice": []int{1, 2, 3},
			},
			model: map[string]any{
				"map":   map[string]int{"two": 2, "one": 1},
				"slice": []int{1, 2, 3},
			},
			want: map[string]any{},
		},
		{
			name: "changed maps and slices",
			aggregate: map[string]any{
				"map":   map[string]int{"one": 1},
				"slice": []int{1, 2, 3},
			},
			model: map[string]any{
				"map":   map[string]int{"one": 1, "two": 2},
				"slice": []int{1, 2, 4},
			},
			want: map[string]any{
				"map":   map[string]int{"one": 1, "two": 2},
				"slice": []int{1, 2, 4},
			},
		},
		{
			name:      "added keys including nil",
			aggregate: map[string]any{"existing": 1},
			model:     map[string]any{"existing": 1, "added": "new", "addedNil": nil},
			want:      map[string]any{"added": "new", "addedNil": nil},
		},
		{
			name:      "removed key has explicit nil marker",
			aggregate: map[string]any{"existing": 1, "removed": "old"},
			model:     map[string]any{"existing": 1},
			want:      map[string]any{"removed": nil},
		},
		{
			name: "unchanged nil and typed nil",
			aggregate: map[string]any{
				"nil":      nil,
				"typedNil": aggregateTypedNil,
			},
			model: map[string]any{
				"nil":      nil,
				"typedNil": modelTypedNil,
			},
			want: map[string]any{},
		},
		{
			name: "changed nil and typed nil",
			aggregate: map[string]any{
				"fromNil":         nil,
				"toNil":           "old",
				"typedNilToValue": aggregateTypedNil,
			},
			model: map[string]any{
				"fromNil":         "new",
				"toNil":           nil,
				"typedNilToValue": typedNilModel,
			},
			want: map[string]any{
				"fromNil":         "new",
				"toNil":           nil,
				"typedNilToValue": typedNilModel,
			},
		},
		{
			name:      "nil interface differs from typed nil",
			aggregate: map[string]any{"value": nil},
			model:     map[string]any{"value": modelTypedNil},
			want:      map[string]any{"value": modelTypedNil},
		},
		{
			name: "nil and empty maps and slices differ",
			aggregate: map[string]any{
				"map":   map[string]int(nil),
				"slice": []int(nil),
			},
			model: map[string]any{
				"map":   map[string]int{},
				"slice": []int{},
			},
			want: map[string]any{
				"map":   map[string]int{},
				"slice": []int{},
			},
		},
		{
			name:      "type aware Equal defines semantic equality",
			aggregate: map[string]any{"value": operationDataTestSemanticValue{ID: "same", Revision: 1}},
			model:     map[string]any{"value": operationDataTestSemanticValue{ID: "same", Revision: 2}},
			want:      map[string]any{},
		},
		{
			name:      "type aware Equal can reject equality",
			aggregate: map[string]any{"value": operationDataTestSemanticValue{ID: "before", Revision: 1}},
			model:     map[string]any{"value": operationDataTestSemanticValue{ID: "after", Revision: 1}},
			want:      map[string]any{"value": operationDataTestSemanticValue{ID: "after", Revision: 1}},
		},
		{
			name:      "different dynamic types are changed",
			aggregate: map[string]any{"value": int(1)},
			model:     map[string]any{"value": int64(1)},
			want:      map[string]any{"value": int64(1)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := NewOperationData(
				operationDataTestModel{valueObjects: tt.aggregate},
				operationDataTestModel{valueObjects: tt.model},
			)

			got := data.GetChangedValueObjects()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("GetChangedValueObjects() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestOperationDataGetChangedValueObjectsIsDeterministic(t *testing.T) {
	modelPointer := &operationDataTestValue{Number: 2}
	aggregate := map[string]any{
		"stable":  "same",
		"removed": "old",
		"map":     map[string]int{"value": 1},
		"slice":   []int{1},
		"pointer": &operationDataTestValue{Number: 1},
	}
	model := map[string]any{
		"stable":  "same",
		"added":   "new",
		"map":     map[string]int{"value": 2},
		"slice":   []int{2},
		"pointer": modelPointer,
	}
	want := map[string]any{
		"added":   "new",
		"removed": nil,
		"map":     map[string]int{"value": 2},
		"slice":   []int{2},
		"pointer": modelPointer,
	}
	data := NewOperationData(
		operationDataTestModel{valueObjects: aggregate},
		operationDataTestModel{valueObjects: model},
	)

	for i := 0; i < 100; i++ {
		if got := data.GetChangedValueObjects(); !reflect.DeepEqual(got, want) {
			t.Fatalf("call %d: GetChangedValueObjects() = %#v, want %#v", i, got, want)
		}
	}
}

func TestOperationDataGetChangedValueObjectsSharedPointerMutationIsNotDetectable(t *testing.T) {
	shared := &operationDataTestValue{Number: 1}
	data := NewOperationData(
		operationDataTestModel{valueObjects: map[string]any{"value": shared}},
		operationDataTestModel{valueObjects: map[string]any{"value": shared}},
	)

	// Both sides now observe Number == 2. OperationData does not take snapshots;
	// callers must preserve a deep before-snapshot or use immutable value objects.
	shared.Number = 2

	if got := data.GetChangedValueObjects(); len(got) != 0 {
		t.Fatalf("GetChangedValueObjects() = %#v, want no detectable changes for shared pointers", got)
	}
}
