package rejected

import (
	lookalike "example.com/lookalike/tacticalpatterns"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

// ChatAnemicModel implements only the lookalike interface. It must receive only
// the QG-010 diagnostic even though it also exposes an exported field and setter.
type ChatAnemicModel struct { // want `QG-010.*ChatAnemicModel`
	state    string
	Exported string
}

func (ChatAnemicModel) ID() uuid.UUID { return uuid.Nil }
func (ChatAnemicModel) SetState(string) {
}

var _ lookalike.AnemicModel = ChatAnemicModel{}

type AnemicModel struct{} // want `QG-010.*AnemicModel`

type InterfaceAnemicModel interface {
	ID() uuid.UUID
}

type baseModel struct {
	id uuid.UUID
}

func (m baseModel) ID() uuid.UUID                   { return m.id }
func (m baseModel) Version() int64                  { return 1 }
func (m baseModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m baseModel) CommandName() string             { return "chat" }
func (m baseModel) SubjectName() string             { return "chat" }
func (m baseModel) Invariants() map[string]any      { return map[string]any{} }
func (m baseModel) GetValueObjects() map[string]any { return map[string]any{} }

type ExportedFieldAnemicModel struct {
	baseModel
	Exported string // want `QG-006/QG-011.*ExportedFieldAnemicModel.*Exported`
	hidden   string
}

type ExportedBase struct {
	Value string
}

type EmbeddedExportedAnemicModel struct {
	baseModel
	ExportedBase // want `QG-006/QG-011.*EmbeddedExportedAnemicModel.*ExportedBase`
}

type SetterAnemicModel struct {
	baseModel
}

func (SetterAnemicModel) SetName(string)   {} // want `QG-006/QG-011.*SetterAnemicModel.*SetName`
func (*SetterAnemicModel) SetID(uuid.UUID) {} // want `QG-006/QG-011.*SetterAnemicModel.*SetID`

type LeakyModel struct {
	baseModel
	Exposed string // want `QG-006/QG-011.*LeakyModel.*Exposed`
}

type MutatingModel struct {
	baseModel
}

func (MutatingModel) SetValue(string) {} // want `QG-006/QG-011.*MutatingModel.*SetValue`
