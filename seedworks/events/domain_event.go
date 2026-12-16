package events

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/google/uuid"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

// ErrInvalidAggregateResult указывает, что результат бизнес-операции не содержит
// данных, необходимых для построения доменного события.
var (
	// ErrInvalidAggregateResult указывает, что результат бизнес-операции не содержит
	// данных, необходимых для построения доменного события.
	ErrInvalidAggregateResult = errors.New("events: invalid aggregate result")

	// ErrAggregateResultNotPublishable указывает, что Exception или неизвестный
	// статус результата нельзя преобразовать в событие для публикации.
	ErrAggregateResultNotPublishable = errors.New("events: aggregate result is not publishable")
)

// DomainEvent — доменное событие предметной области.
type DomainEvent struct {
	// AggregateID — идентификатор экземпляра агрегата.
	AggregateID uuid.UUID `json:"id"`

	// Ver — версия агрегата, над которой выполнялась команда.
	Ver int64 `json:"version"`

	// Command — имя бизнес-операции (доменное событие).
	Command *CommandToAggregateData `json:"command"`

	// ChangedValueObjects — словарь изменившихся объект-значений.
	ChangedValueObjects map[string]any `json:"changedValueObjects"`

	// BoundedContextName — имя ограниченного контекста, в котором произошло событие.
	BoundedContextName string `json:"boundedContext"`

	// ContextName — имя ограниченного контекста.
	ContextName string `json:"contextName"`

	// MsVersion — версия микросервиса.
	MsVersion int `json:"microserviceVersion"`

	// ResultStatus — результат доменной операции.
	ResultStatus result.DomainOperationResult `json:"result"`

	// ResultReason — причина ошибки при выполнении доменной операции.
	ResultReason string `json:"reason"`
}

// ID возвращает идентификатор агрегата.
func (e *DomainEvent) ID() uuid.UUID { return e.AggregateID }

// Version возвращает версию агрегата.
func (e *DomainEvent) Version() int64 { return e.Ver }

// CorrelationToken возвращает маркер корреляции команды.
// Для nil-события или события без команды возвращает uuid.Nil.
func (e *DomainEvent) CorrelationToken() uuid.UUID {
	if e == nil || e.Command == nil {
		return uuid.Nil
	}
	return e.Command.CorrToken
}

// Result возвращает результат доменной операции.
func (e *DomainEvent) Result() result.DomainOperationResult { return e.ResultStatus }

// Reason возвращает причину ошибки при выполнении доменной операции.
func (e *DomainEvent) Reason() string { return e.ResultReason }

// NewDomainEvent создаёт доменное событие.
// Команда и словарь изменений копируются при создании события. Копирование
// объектов-значений внутри словаря не выполняется: они должны быть неизменяемыми.
func NewDomainEvent(
	id uuid.UUID,
	version int64,
	command *CommandToAggregateData,
	changedValueObjects map[string]any,
	description definition.BoundedContextDescription,
	resultStatus result.DomainOperationResult,
	reason string,
) *DomainEvent {
	var commandSnapshot *CommandToAggregateData
	if command != nil {
		snapshot := *command
		commandSnapshot = &snapshot
	}

	return &DomainEvent{
		AggregateID:         id,
		Ver:                 version,
		Command:             commandSnapshot,
		ChangedValueObjects: snapshotChangedValueObjects(changedValueObjects),
		BoundedContextName:  description.ContextName,
		ContextName:         description.ContextName,
		MsVersion:           description.MicroserviceVersion,
		ResultStatus:        resultStatus,
		ResultReason:        reason,
	}
}

// NewDomainEventFromResult создаёт доменное событие из результата бизнес-операции.
// Для неполных входных данных возвращает nil. Используйте
// NewDomainEventFromResultChecked, чтобы получить причину ошибки.
func NewDomainEventFromResult(r *result.AggregateResult) *DomainEvent {
	event, _ := NewDomainEventFromResultChecked(r)
	return event
}

// NewDomainEventFromResultChecked создаёт доменное событие из результата
// бизнес-операции и возвращает ошибку для nil-результата, nil-данных операции,
// nil-агрегата или nil-модели (включая типизированные nil в интерфейсах).
func NewDomainEventFromResultChecked(r *result.AggregateResult) (*DomainEvent, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: result is nil", ErrInvalidAggregateResult)
	}
	if r.OperationData == nil {
		return nil, fmt.Errorf("%w: operation data is nil", ErrInvalidAggregateResult)
	}
	if isNilEventInput(r.OperationData.Aggregate) {
		return nil, fmt.Errorf("%w: aggregate is nil", ErrInvalidAggregateResult)
	}
	if isNilEventInput(r.OperationData.Model) {
		return nil, fmt.Errorf("%w: model is nil", ErrInvalidAggregateResult)
	}

	if r.ResultStatus != result.Success && r.ResultStatus != result.WithWarnings {
		return nil, fmt.Errorf("%w: result status %d", ErrAggregateResultNotPublishable, r.ResultStatus)
	}

	reason := ""
	if len(r.Reasons) > 0 {
		reason = r.Reasons[0]
	}

	cmd := NewCommandToAggregate(
		r.OperationData.Model.CorrelationToken(),
		r.OperationData.Model.CommandName(),
		r.OperationData.Model.SubjectName(),
		r.OperationData.Model.Version(),
	)

	return NewDomainEvent(
		r.OperationData.Aggregate.ID(),
		r.OperationData.Aggregate.Version(),
		cmd,
		r.OperationData.GetChangedValueObjects(),
		r.BoundedContext,
		r.ResultStatus,
		reason,
	), nil
}

func snapshotChangedValueObjects(changed map[string]any) map[string]any {
	if changed == nil {
		return nil
	}
	snapshot := make(map[string]any, len(changed))
	for name, value := range changed {
		snapshot[name] = value
	}
	return snapshot
}

func isNilEventInput(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}
