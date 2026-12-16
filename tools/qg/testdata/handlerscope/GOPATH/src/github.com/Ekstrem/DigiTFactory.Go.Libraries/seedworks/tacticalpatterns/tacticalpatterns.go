package tacticalpatterns

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/google/uuid"
)

type AnemicModel interface {
	ID() uuid.UUID
}

func Commit[T AnemicModel](aggregate T, model T, command any) *result.AggregateResult {
	return nil
}
