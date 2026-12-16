package serializationlookalikes

import (
	encodingjson "encoding/json"

	fakeevents "example.com/serializationlookalike/events"
	json "example.com/serializationlookalike/json"
	fakepostgres "example.com/serializationlookalike/postgres"
	fakeresult "example.com/serializationlookalike/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type LocalEvent struct {
	ChangedValueObjects map[string]any
}

func LookalikeJSONPackageMarshal(data *result.OperationData) ([]byte, error) {
	return json.Marshal(data.GetChangedValueObjects())
}

func LookalikeJSONPackageUnmarshal(entry postgres.DomainEventEntry) error {
	var out map[string]any
	return json.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &out)
}

func LookalikeResultMarshal(data *fakeresult.OperationData) ([]byte, error) {
	return encodingjson.Marshal(data.GetChangedValueObjects())
}

func LookalikeEventMarshal(event *fakeevents.DomainEvent) ([]byte, error) {
	return encodingjson.Marshal(event.ChangedValueObjects)
}

func LookalikeEntryUnmarshal(entry fakepostgres.DomainEventEntry) error {
	var out map[string]any
	return encodingjson.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &out)
}

func LocalEventMarshal(event LocalEvent) ([]byte, error) {
	return encodingjson.Marshal(event.ChangedValueObjects)
}
