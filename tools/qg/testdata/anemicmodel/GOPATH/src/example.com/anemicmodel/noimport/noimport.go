package noimport

import (
	tacticalpatterns "example.com/lookalike/tacticalpatterns"
	"github.com/google/uuid"
)

type ChatAnemicModel struct {
	Exported string
}

func (ChatAnemicModel) ID() uuid.UUID { return uuid.Nil }
func (ChatAnemicModel) SetExported(string) {
}

var _ tacticalpatterns.AnemicModel = ChatAnemicModel{}
