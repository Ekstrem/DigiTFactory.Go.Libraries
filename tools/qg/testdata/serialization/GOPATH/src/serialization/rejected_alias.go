package serialization

import (
	j "encoding/json"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository/postgres"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

func AliasImportMarshal(data *result.OperationData) ([]byte, error) {
	return j.Marshal(data.GetChangedValueObjects()) // want "QG-311.*QG-309.*Marshal"
}

func AliasImportUnmarshal(entry postgres.DomainEventEntry) error {
	var out map[string]any
	return j.Unmarshal([]byte(entry.ChangedValueObjectsJSON), &out) // want "QG-311.*QG-309.*Unmarshal"
}
