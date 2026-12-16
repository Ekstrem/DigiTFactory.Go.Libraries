package skipped

import (
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type productionBase struct {
	id uuid.UUID
}

func (m productionBase) ID() uuid.UUID                   { return m.id }
func (m productionBase) Version() int64                  { return 1 }
func (m productionBase) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m productionBase) CommandName() string             { return "skipped" }
func (m productionBase) SubjectName() string             { return "skipped" }
func (m productionBase) Invariants() map[string]any      { return map[string]any{} }
func (m productionBase) GetValueObjects() map[string]any { return map[string]any{} }

type ProductionModel struct {
	productionBase
}

func (ProductionModel) WithGenerated(string) {}
