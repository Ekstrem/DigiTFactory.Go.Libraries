package commandcorrelationfixture

import "github.com/google/uuid"

type MissingTokenCommand struct {
	Name string
}

type ValidCommand struct {
	CorrelationToken uuid.UUID
}
