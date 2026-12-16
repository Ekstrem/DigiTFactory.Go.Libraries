package entities

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type Customer struct {
	id uuid.UUID
}

func (Customer) ID() uuid.UUID      { return uuid.Nil }
func (Customer) SeedVersion() int64 { return 1 }

var _ tacticalpatterns.AnemicModel = Customer{}

type Plain struct {
	Name string
}
