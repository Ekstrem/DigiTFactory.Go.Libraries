package result

import "github.com/google/uuid"

type AnemicModelView interface {
	ID() uuid.UUID
	Version() int64
	CorrelationToken() uuid.UUID
	CommandName() string
	SubjectName() string
	GetValueObjects() map[string]any
}
