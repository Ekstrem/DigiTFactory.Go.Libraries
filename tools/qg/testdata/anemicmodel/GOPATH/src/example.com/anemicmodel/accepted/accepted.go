package accepted

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type ChatAnemicModel struct {
	id     uuid.UUID
	name   string
	status string
}

func (m ChatAnemicModel) ID() uuid.UUID                   { return m.id }
func (m ChatAnemicModel) Version() int64                  { return 1 }
func (m ChatAnemicModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m ChatAnemicModel) CommandName() string             { return "chat.rename" }
func (m ChatAnemicModel) SubjectName() string             { return "chat" }
func (m ChatAnemicModel) Invariants() map[string]any      { return map[string]any{} }
func (m ChatAnemicModel) GetValueObjects() map[string]any { return map[string]any{} }

func (m ChatAnemicModel) GetName() string { return m.name }

func (m ChatAnemicModel) WithName(name string) ChatAnemicModel {
	m.name = name
	return m
}

var _ tacticalpatterns.AnemicModel = ChatAnemicModel{}

type PointerAnemicModel struct {
	id uuid.UUID
}

func (m *PointerAnemicModel) ID() uuid.UUID                   { return m.id }
func (m *PointerAnemicModel) Version() int64                  { return 1 }
func (m *PointerAnemicModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m *PointerAnemicModel) CommandName() string             { return "chat.pointer" }
func (m *PointerAnemicModel) SubjectName() string             { return "chat" }
func (m *PointerAnemicModel) Invariants() map[string]any      { return map[string]any{} }
func (m *PointerAnemicModel) GetValueObjects() map[string]any { return map[string]any{} }

var _ tacticalpatterns.AnemicModel = (*PointerAnemicModel)(nil)

type AliasChatAnemicModel = ChatAnemicModel

type AliasBrokenAnemicModel = int

type Plain struct {
	Value string
}

func (p *Plain) SetValue(value string) {
	p.Value = value
}
