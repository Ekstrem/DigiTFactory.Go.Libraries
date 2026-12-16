package mutationrejected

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
func (m baseModel) CommandName() string             { return "mutationrejected" }
func (m baseModel) SubjectName() string             { return "mutationrejected" }
func (m baseModel) Invariants() map[string]any      { return map[string]any{} }
func (m baseModel) GetValueObjects() map[string]any { return map[string]any{} }

type FieldAssignAnemicModel struct {
	baseModel
	name string
}

func (m *FieldAssignAnemicModel) Rename(name string) {
	m.name = name // want `QG-008/QG-011.*FieldAssignAnemicModel.*Rename`
}

var _ tacticalpatterns.AnemicModel = (*FieldAssignAnemicModel)(nil)

type CompoundAnemicModel struct {
	baseModel
	count int
}

func (m *CompoundAnemicModel) Add(delta int) {
	m.count += delta // want `QG-008/QG-011.*CompoundAnemicModel.*Add`
}

func (m *CompoundAnemicModel) Subtract(delta int) {
	m.count -= delta // want `QG-008/QG-011.*CompoundAnemicModel.*Subtract`
}

var _ tacticalpatterns.AnemicModel = (*CompoundAnemicModel)(nil)

type IncDecAnemicModel struct {
	baseModel
	count int
}

func (m *IncDecAnemicModel) Bump() {
	m.count++ // want `QG-008/QG-011.*IncDecAnemicModel.*Bump`
}

func (m *IncDecAnemicModel) Drop() {
	m.count-- // want `QG-008/QG-011.*IncDecAnemicModel.*Drop`
}

var _ tacticalpatterns.AnemicModel = (*IncDecAnemicModel)(nil)

type nestedState struct {
	value string
}

type IndexAnemicModel struct {
	baseModel
	items  []string
	lookup map[string]string
	state  nestedState
}

func (m *IndexAnemicModel) ReplaceFirst(value string) {
	m.items[0] = value // want `QG-008/QG-011.*IndexAnemicModel.*ReplaceFirst`
}

func (m *IndexAnemicModel) Put(key, value string) {
	m.lookup[key] = value // want `QG-008/QG-011.*IndexAnemicModel.*Put`
}

func (m *IndexAnemicModel) ReplaceState(value string) {
	m.state.value = value // want `QG-008/QG-011.*IndexAnemicModel.*ReplaceState`
}

var _ tacticalpatterns.AnemicModel = (*IndexAnemicModel)(nil)

type DerefAnemicModel struct {
	baseModel
	name string
}

func (m *DerefAnemicModel) Reset() {
	*m = DerefAnemicModel{} // want `QG-008/QG-011.*DerefAnemicModel.*Reset`
}

var _ tacticalpatterns.AnemicModel = (*DerefAnemicModel)(nil)

type DeleteAnemicModel struct {
	baseModel
	entries map[string]int
}

func (m *DeleteAnemicModel) Remove(key string) {
	delete(m.entries, key) // want `QG-008/QG-011.*DeleteAnemicModel.*Remove`
}

var _ tacticalpatterns.AnemicModel = (*DeleteAnemicModel)(nil)

type ClearAnemicModel struct {
	baseModel
	items []string
}

func (m *ClearAnemicModel) Empty() {
	clear(m.items) // want `QG-008/QG-011.*ClearAnemicModel.*Empty`
}

var _ tacticalpatterns.AnemicModel = (*ClearAnemicModel)(nil)

type SetMutationAnemicModel struct {
	baseModel
	name string
}

func (m *SetMutationAnemicModel) SetName(name string) { // want `QG-006/QG-011.*SetMutationAnemicModel.*SetName`
	m.name = name // want `QG-008/QG-011.*SetMutationAnemicModel.*SetName`
}

var _ tacticalpatterns.AnemicModel = (*SetMutationAnemicModel)(nil)

// CounterState implements AnemicModel without the AnemicModel name suffix.
type CounterState struct {
	baseModel
	count int
}

func (c *CounterState) Increment() {
	c.count++ // want `QG-008/QG-011.*CounterState.*Increment`
}

var _ tacticalpatterns.AnemicModel = (*CounterState)(nil)
