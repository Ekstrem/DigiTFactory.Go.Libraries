package accepted

import "github.com/google/uuid"

type FieldCommand struct {
	CorrelationToken uuid.UUID
}

type MethodCommand struct{}

func (MethodCommand) CorrelationToken() uuid.UUID { return uuid.Nil }

type PointerMethodCommand struct{}

func (*PointerMethodCommand) CorrelationToken() uuid.UUID { return uuid.Nil }

type Plain struct {
	Name string
}

type MissingAliasCommand = Plain

type InterfaceCommand interface {
	CorrelationToken() uuid.UUID
}

type DefinedCommand string

type Response struct {
	CorrelationToken string
}
