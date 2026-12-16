package serialization

import (
	"encoding/json"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func DirectChangedValueObjectsMarshal(data *result.OperationData) ([]byte, error) {
	return json.Marshal(data.GetChangedValueObjects()) // want "QG-311.*QG-309.*Marshal"
}

func NestedResultMarshal(value *result.AggregateResult) ([]byte, error) {
	return json.Marshal(value.OperationData.GetChangedValueObjects()) // want "QG-311.*QG-309.*Marshal"
}

func DirectEventChangedMarshal(event *events.DomainEvent) ([]byte, error) {
	return json.Marshal(event.ChangedValueObjects) // want "QG-311.*QG-309.*Marshal"
}

func LocalResultMarshal(data *result.OperationData) ([]byte, error) {
	changed := data.GetChangedValueObjects()
	return json.Marshal(changed) // want "QG-311.*QG-309.*Marshal"
}

func VarEventMarshal(event *events.DomainEvent) ([]byte, error) {
	var changed = event.ChangedValueObjects
	return json.Marshal(changed) // want "QG-311.*QG-309.*Marshal"
}

func MultipleLocalMarshal(data *result.OperationData) ([]byte, error) {
	changed := data.GetChangedValueObjects()
	alias := changed
	return json.Marshal(alias) // want "QG-311.*QG-309.*Marshal"
}

func DirectChangedJSONUnmarshal(entry postgres.DomainEventEntry) error {
	var out map[string]any
	return json.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &out) // want "QG-311.*QG-309.*Unmarshal"
}

func PointerChangedJSONUnmarshal(entry *postgres.DomainEventEntry) error {
	var out map[string]any
	return json.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &out) // want "QG-311.*QG-309.*Unmarshal"
}

func LocalChangedJSONUnmarshal(entry postgres.DomainEventEntry) error {
	raw := []byte(entry.ChangedValueObjectsJSON)
	var out map[string]any
	return json.Unmarshal(raw, &out) // want "QG-311.*QG-309.*Unmarshal"
}

func StringLocalChangedJSONUnmarshal(entry postgres.DomainEventEntry) error {
	changed := entry.ChangedValueObjectsJSON
	raw := []byte(changed)
	var out map[string]any
	return json.Unmarshal(raw, &out) // want "QG-311.*QG-309.*Unmarshal"
}
