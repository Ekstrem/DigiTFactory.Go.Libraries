package entitieslookalike

import (
	lookalike "example.com/lookalike/tacticalpatterns"
	"github.com/google/uuid"
)

type Customer struct {
	id uuid.UUID
}

func (Customer) ID() uuid.UUID { return uuid.Nil }

var _ lookalike.AnemicModel = Customer{}
