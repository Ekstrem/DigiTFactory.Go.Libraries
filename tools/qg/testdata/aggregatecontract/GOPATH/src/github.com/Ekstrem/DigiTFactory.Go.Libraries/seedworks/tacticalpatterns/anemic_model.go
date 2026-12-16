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

type FrameworkModel struct {
	id uuid.UUID
}

func (m *FrameworkModel) ID() uuid.UUID                   { return m.id }
func (m *FrameworkModel) Version() int64                  { return 0 }
func (m *FrameworkModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m *FrameworkModel) CommandName() string             { return "framework" }
func (m *FrameworkModel) SubjectName() string             { return "tacticalpatterns" }
func (m *FrameworkModel) Invariants() map[string]any      { return map[string]any{} }
func (m *FrameworkModel) GetValueObjects() map[string]any { return map[string]any{} }

var _ AnemicModel = (*FrameworkModel)(nil)

// Aggregate intentionally looks like a violating consumer aggregate so the
// framework-package skip is exercised by the analyzer tests.
type Aggregate struct {
	Operations map[string]any
}

func (a *Aggregate) Run() int { return 0 }
