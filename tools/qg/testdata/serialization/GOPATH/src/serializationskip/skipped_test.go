package serializationskip

import (
	"encoding/json"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func TestOnlyMarshal(data *result.OperationData) ([]byte, error) {
	return json.Marshal(data.GetChangedValueObjects())
}

func TestOnlyUnmarshal(entry postgres.DomainEventEntry) error {
	var out map[string]any
	return json.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &out)
}
