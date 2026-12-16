package tacticalpatterns

import (
	"errors"
	"reflect"

	"github.com/google/uuid"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

// ErrNilComplexKey указывает, что комплексный ключ анемичной модели не задан.
var ErrNilComplexKey = errors.New("tacticalpatterns: complex key is nil")

// AnemicModel описывает анемичную модель ограниченного контекста для фабрики создания агрегата.
// Анемичная модель должна содержать объект-значения.
type AnemicModel interface {
	characteristics.HasGuidKey
	characteristics.HasInt64Version
	characteristics.CommandSubject
	characteristics.HasGuidCorrelationToken
	characteristics.HasValueObjects

	// Также реализует AnemicModelView для использования в result
	result.AnemicModelView
}

// BaseAnemicModel — базовая реализация анемичной модели.
type BaseAnemicModel struct {
	AggregateID      uuid.UUID      `json:"id"`
	AggregateVersion int64          `json:"version"`
	CorrToken        uuid.UUID      `json:"correlationToken"`
	ValueObjects     map[string]any `json:"invariants"`
	commandName      string
	subjectName      string
}

// NewBaseAnemicModel создаёт анемичную модель из комплексного ключа и набора объект-значений.
// Для nil-ключа возвращает пустую модель с пустым словарём объектов-значений.
// Используйте NewBaseAnemicModelChecked, чтобы получить ошибку валидации ключа.
func NewBaseAnemicModel(key characteristics.ComplexKey, invariants map[string]any) BaseAnemicModel {
	model, err := NewBaseAnemicModelChecked(key, invariants)
	if err != nil {
		return BaseAnemicModel{ValueObjects: make(map[string]any)}
	}
	return model
}

// NewBaseAnemicModelChecked создаёт анемичную модель или возвращает
// ErrNilComplexKey для nil-ключа (включая типизированный nil в интерфейсе).
// Входной словарь копируется; объекты-значения внутри него должны быть неизменяемыми.
func NewBaseAnemicModelChecked(key characteristics.ComplexKey, invariants map[string]any) (BaseAnemicModel, error) {
	if isNilAnemicModelInput(key) {
		return BaseAnemicModel{}, ErrNilComplexKey
	}
	return BaseAnemicModel{
		AggregateID:      key.ID(),
		AggregateVersion: key.Version(),
		CorrToken:        key.CorrelationToken(),
		ValueObjects:     copyAnemicModelValueObjects(invariants),
	}, nil
}

// NewBaseAnemicModelWithCommandMetadata создаёт анемичную модель и сохраняет
// имена команды и субъекта. Для nil-ключа возвращает пустую модель, как
// NewBaseAnemicModel, но с указанными именами.
func NewBaseAnemicModelWithCommandMetadata(
	key characteristics.ComplexKey,
	invariants map[string]any,
	commandName string,
	subjectName string,
) BaseAnemicModel {
	model := NewBaseAnemicModel(key, invariants)
	model.commandName = commandName
	model.subjectName = subjectName
	return model
}

// ID возвращает идентификатор сущности.
func (m BaseAnemicModel) ID() uuid.UUID { return m.AggregateID }

// Version возвращает версию агрегата.
func (m BaseAnemicModel) Version() int64 { return m.AggregateVersion }

// CorrelationToken возвращает маркер корреляции.
func (m BaseAnemicModel) CorrelationToken() uuid.UUID { return m.CorrToken }

// CommandName возвращает имя команды (по умолчанию пустая строка).
func (m BaseAnemicModel) CommandName() string { return m.commandName }

// SubjectName возвращает имя субъекта бизнес-операции (по умолчанию пустая строка).
func (m BaseAnemicModel) SubjectName() string { return m.subjectName }

// Invariants возвращает защитную копию словаря объектов-значений (инвариантов) модели.
// Объекты-значения внутри словаря не копируются и должны быть неизменяемыми.
func (m BaseAnemicModel) Invariants() map[string]any {
	return copyAnemicModelValueObjects(m.ValueObjects)
}

// GetValueObjects возвращает защитную копию объектов-значений модели.
// Объекты-значения внутри словаря не копируются и должны быть неизменяемыми.
func (m BaseAnemicModel) GetValueObjects() map[string]any {
	return copyAnemicModelValueObjects(m.ValueObjects)
}

func copyAnemicModelValueObjects(valueObjects map[string]any) map[string]any {
	copied := make(map[string]any, len(valueObjects))
	for name, value := range valueObjects {
		copied[name] = value
	}
	return copied
}

func isNilAnemicModelInput(value any) bool {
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
