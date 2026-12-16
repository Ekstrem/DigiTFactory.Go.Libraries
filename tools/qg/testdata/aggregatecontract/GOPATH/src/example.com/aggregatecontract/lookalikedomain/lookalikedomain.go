package lookalikedomain

import (
	lookalike "example.com/aggregatecontract/lookalike/tacticalpatterns"
	"github.com/google/uuid"
)

type Model struct {
	id uuid.UUID
}

func (m Model) ID() uuid.UUID { return m.id }

var _ lookalike.AnemicModel = Model{}

type Aggregate struct {
	Exported string
}

func (a *Aggregate) Bad() int { return 0 }
