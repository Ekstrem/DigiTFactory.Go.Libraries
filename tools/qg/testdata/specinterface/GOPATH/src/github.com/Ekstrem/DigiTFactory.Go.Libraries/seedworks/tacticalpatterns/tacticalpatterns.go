package tacticalpatterns

import "github.com/google/uuid"

type AnemicModel interface {
	ID() uuid.UUID
	Version() int64
	CorrelationToken() uuid.UUID
	CommandName() string
	SubjectName() string
	Invariants() map[string]any
	GetValueObjects() map[string]any
}

type Validator interface {
	ValidateModel(model AnemicModel) bool
}

type BusinessOperationValidator interface {
	Validator
	Name() string
}

// FrameworkValidator intentionally looks like a violating consumer target so
// the framework-package skip is exercised by the analyzer tests.
type FrameworkValidator struct{}
