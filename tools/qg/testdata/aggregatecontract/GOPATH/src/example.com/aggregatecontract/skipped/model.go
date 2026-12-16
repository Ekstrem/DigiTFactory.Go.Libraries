package skipped

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type MessageModel struct {
	id uuid.UUID
}

func (m MessageModel) ID() uuid.UUID                   { return m.id }
func (m MessageModel) Version() int64                  { return 0 }
func (m MessageModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m MessageModel) CommandName() string             { return "SendMessage" }
func (m MessageModel) SubjectName() string             { return "Chat" }
func (m MessageModel) Invariants() map[string]any      { return map[string]any{} }
func (m MessageModel) GetValueObjects() map[string]any { return map[string]any{} }

var _ tacticalpatterns.AnemicModel = MessageModel{}

type Aggregate struct {
	model *MessageModel
}

func NewAggregate(model *MessageModel) *Aggregate {
	return &Aggregate{model: model}
}

type MissingFactoryAggregate struct{} // want `QG-005.*factory NewMissingFactoryAggregate`
