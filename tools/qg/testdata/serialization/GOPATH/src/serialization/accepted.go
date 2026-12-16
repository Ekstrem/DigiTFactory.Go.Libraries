package serialization

import (
	"encoding/json"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type ReadModel struct {
	Name    string
	Changed map[string]any
}

type ChangedValueObjectsSerializer interface {
	Marshal(value map[string]any) ([]byte, error)
}

func CustomTypedSerializer(serializer ChangedValueObjectsSerializer, data *result.OperationData) ([]byte, error) {
	return serializer.Marshal(data.GetChangedValueObjects())
}

func OrdinaryReadModelJSON(model ReadModel) ([]byte, error) {
	return json.Marshal(model)
}

func OrdinaryMapJSON(values map[string]any) ([]byte, error) {
	return json.Marshal(values)
}

func OrdinaryDTOJSON(entry postgres.DomainEventEntry) ([]byte, error) {
	return json.Marshal(entry)
}

func OrdinaryReadModelUnmarshal(raw []byte) (ReadModel, error) {
	var model ReadModel
	err := json.Unmarshal(raw, &model)
	return model, err
}

func OtherFieldUnmarshal(entry postgres.DomainEventEntry) error {
	var out map[string]any
	return json.Unmarshal([]byte(entry.OtherJSON), &out)
}

func OtherOperationDataMethod(data *result.OperationData) ([]byte, error) {
	return json.Marshal(data.GetOtherValueObjects())
}

func OtherEventField(event *events.DomainEvent) ([]byte, error) {
	return json.Marshal(event.OtherValueObjects)
}
