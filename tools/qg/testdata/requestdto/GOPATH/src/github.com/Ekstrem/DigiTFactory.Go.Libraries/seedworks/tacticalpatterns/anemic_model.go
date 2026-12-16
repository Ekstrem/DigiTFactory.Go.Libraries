package tacticalpatterns

import "github.com/google/uuid"

type AnemicModel interface {
	ID() uuid.UUID
	SeedVersion() int64
}
