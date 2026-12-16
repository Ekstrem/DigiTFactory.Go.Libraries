package accepted

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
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

// Aggregate follows the current Chat.Go naming and factory pattern.
type Aggregate struct {
	model *MessageModel
}

func (a *Aggregate) SendMessage() *result.AggregateResult {
	return nil
}

func (a *Aggregate) CurrentState() result.AggregateResult {
	return result.AggregateResult{}
}

func (a *Aggregate) GetValueObjects() map[string]any {
	return map[string]any{}
}

func (a *Aggregate) helper() int {
	return 0
}

func BuildOperation() int {
	return 0
}

// ChatAggregate follows the legacy suffix naming and value-returning factory.
type ChatAggregate struct {
	model *MessageModel
}

func (c ChatAggregate) Operation() result.AggregateResult {
	return result.AggregateResult{}
}

func (c *ChatAggregate) PointerOperation() *result.AggregateResult {
	return nil
}

// AggregateInfo is outside the target naming rule.
type AggregateInfo struct {
	Exported string
}

func (n *AggregateInfo) Bad() int {
	return 0
}
