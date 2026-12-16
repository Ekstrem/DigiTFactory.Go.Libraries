package rejected

import (
	lookalike "example.com/aggregatecontract/lookalike/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type MessageModel struct {
	id uuid.UUID
}

func (m *MessageModel) ID() uuid.UUID                   { return m.id }
func (m *MessageModel) Version() int64                  { return 0 }
func (m *MessageModel) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m *MessageModel) CommandName() string             { return "SendMessage" }
func (m *MessageModel) SubjectName() string             { return "Chat" }
func (m *MessageModel) Invariants() map[string]any      { return map[string]any{} }
func (m *MessageModel) GetValueObjects() map[string]any { return map[string]any{} }

var _ tacticalpatterns.AnemicModel = (*MessageModel)(nil)

type Aggregate struct { // want `QG-005.*factory NewAggregate`
	model    *MessageModel
	Exported string // want `QG-005.*Aggregate.*Exported`
}

func NewAggregate(model *MessageModel) int { return 0 }

func (a *Aggregate) Send() *result.AggregateResult                { return nil }
func (a *Aggregate) Value() result.AggregateResult                { return result.AggregateResult{} }
func (a *Aggregate) GetValueObjects() map[string]any              { return map[string]any{} }
func (a *Aggregate) Bad() int                                     { return 0 }        // want `QG-007.*Aggregate.*Bad`
func (a *Aggregate) Lookalike() *lookalike.AggregateResult        { return nil }      // want `QG-007.*Aggregate.*Lookalike`
func (a *Aggregate) TwoResults() (*result.AggregateResult, error) { return nil, nil } // want `QG-007.*Aggregate.*TwoResults`
func (a *Aggregate) hidden() int                                  { return 0 }

type ChatAggregate struct { // want `QG-005.*factory NewChatAggregate`
	model *MessageModel
}

func NewChatAggregate(model *MessageModel) *Aggregate { return nil }

func (c *ChatAggregate) Run() int { return 0 } // want `QG-007.*ChatAggregate.*Run`

type ValueAggregate struct {
	ExportedOne string // want `QG-005.*ValueAggregate.*ExportedOne`
	ExportedTwo string // want `QG-005.*ValueAggregate.*ExportedTwo`
}

func NewValueAggregate() ValueAggregate { return ValueAggregate{} }

func (v ValueAggregate) OK() *result.AggregateResult { return nil }
func (v ValueAggregate) Bad() string                 { return "" } // want `QG-007.*ValueAggregate.*Bad`

type BadFactoryAggregate struct{} // want `QG-005.*factory NewBadFactoryAggregate`

func NewBadFactoryAggregate() (*BadFactoryAggregate, error) { return nil, nil }

type MissingFactoryAggregate struct{} // want `QG-005.*factory NewMissingFactoryAggregate`

func (m MissingFactoryAggregate) Use() *result.AggregateResult { return nil }

type AliasAggregate = int

type AggregateInfo struct {
	Exported string
}

func (n *AggregateInfo) Bad() int { return 0 }
