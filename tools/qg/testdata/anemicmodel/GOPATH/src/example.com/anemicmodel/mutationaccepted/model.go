package mutationaccepted

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type baseModel struct {
	id uuid.UUID
}

func (m baseModel) ID() uuid.UUID                   { return m.id }
func (m baseModel) Version() int64                  { return 1 }
func (m baseModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m baseModel) CommandName() string             { return "mutationaccepted" }
func (m baseModel) SubjectName() string             { return "mutationaccepted" }
func (m baseModel) Invariants() map[string]any      { return map[string]any{} }
func (m baseModel) GetValueObjects() map[string]any { return map[string]any{} }

// ReadOnlyAnemicModel only reads receiver fields from its pointer methods.
type ReadOnlyAnemicModel struct {
	baseModel
	name  string
	items []string
}

func (m *ReadOnlyAnemicModel) GetName() string   { return m.name }
func (m *ReadOnlyAnemicModel) FirstItem() string { return m.items[0] }
func (m *ReadOnlyAnemicModel) ItemCount() int    { return len(m.items) }

var _ tacticalpatterns.AnemicModel = (*ReadOnlyAnemicModel)(nil)

// LocalCopyAnemicModel mutates only a local copy of the receiver.
type LocalCopyAnemicModel struct {
	baseModel
	name string
}

func (m *LocalCopyAnemicModel) WithName(name string) LocalCopyAnemicModel {
	candidate := *m
	candidate.name = name
	return candidate
}

var _ tacticalpatterns.AnemicModel = (*LocalCopyAnemicModel)(nil)

// ShadowedReceiverAnemicModel mutates a shadowing local copy, not the receiver.
type ShadowedReceiverAnemicModel struct {
	baseModel
	name string
}

func (m *ShadowedReceiverAnemicModel) WithName(name string) ShadowedReceiverAnemicModel {
	{
		m := *m
		m.name = name
		return m
	}
}

var _ tacticalpatterns.AnemicModel = (*ShadowedReceiverAnemicModel)(nil)

// ValueReceiverAnemicModel writes its value-receiver copy, not the original.
type ValueReceiverAnemicModel struct {
	baseModel
	name string
}

func (m ValueReceiverAnemicModel) WithName(name string) ValueReceiverAnemicModel {
	m.name = name
	return m
}

var _ tacticalpatterns.AnemicModel = ValueReceiverAnemicModel{}

// SkippedMutationAnemicModel has mutation methods only in generated and test files.
type SkippedMutationAnemicModel struct {
	baseModel
	name string
}

var _ tacticalpatterns.AnemicModel = (*SkippedMutationAnemicModel)(nil)
