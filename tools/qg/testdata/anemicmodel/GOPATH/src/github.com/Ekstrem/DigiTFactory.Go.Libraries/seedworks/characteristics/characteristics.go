package characteristics

import "github.com/google/uuid"

type HasGuidKey interface {
	ID() uuid.UUID
}

type HasInt64Version interface {
	Version() int64
}

type CommandSubject interface {
	CommandName() string
	SubjectName() string
}

type HasGuidCorrelationToken interface {
	CorrelationToken() uuid.UUID
}

type HasValueObjects interface {
	Invariants() map[string]any
	GetValueObjects() map[string]any
}
