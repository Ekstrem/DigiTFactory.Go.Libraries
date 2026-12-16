package tacticalpatterns

import "github.com/google/uuid"

type AnemicModel interface {
	ID() uuid.UUID
}

type Validator interface {
	ValidateModel(model AnemicModel) bool
}

type BusinessOperationValidator interface {
	Validator
	Name() string
}
