package frameworkanemic

import (
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type FrameworkAnemicModel struct {
	Exported string
}

func (FrameworkAnemicModel) ID() uuid.UUID { return uuid.Nil }
