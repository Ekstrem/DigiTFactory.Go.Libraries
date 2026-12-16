package rejected

import (
	lookalike "example.com/commandcorrelation/lookalike/uuid"
	"github.com/google/uuid"
)

type MissingTokenCommand struct { // want `QG-207.*MissingTokenCommand`
	ID uuid.UUID
}

type WrongTypeCommand struct { // want `QG-207.*WrongTypeCommand`
	CorrelationToken string
}

type LookalikeUUIDCommand struct { // want `QG-207.*LookalikeUUIDCommand`
	CorrelationToken lookalike.UUID
}

type UnexportedFieldCommand struct { // want `QG-207.*UnexportedFieldCommand`
	correlationToken uuid.UUID
}

type WrongReturnMethodCommand struct{} // want `QG-207.*WrongReturnMethodCommand`

func (WrongReturnMethodCommand) CorrelationToken() string { return "" }

type TwoResultMethodCommand struct{} // want `QG-207.*TwoResultMethodCommand`

func (TwoResultMethodCommand) CorrelationToken() (uuid.UUID, error) {
	return uuid.Nil, nil
}
