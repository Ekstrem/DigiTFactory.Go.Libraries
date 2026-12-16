package nondomain

import (
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type NotAModel struct {
	id uuid.UUID
}

func (n NotAModel) ID() uuid.UUID { return n.id }

type Aggregate struct {
	Exported string
}

func (a *Aggregate) Bad() int { return 0 }
