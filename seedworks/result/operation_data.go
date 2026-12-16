package result

import (
	"reflect"

	"github.com/google/uuid"
)

// AnemicModelView предоставляет минимальный набор данных анемичной модели,
// необходимый для построения результата операции.
// Позволяет избежать циклической зависимости с пакетом tacticalpatterns.
type AnemicModelView interface {
	// ID возвращает идентификатор агрегата.
	ID() uuid.UUID

	// Version возвращает версию агрегата.
	Version() int64

	// CorrelationToken возвращает маркер корреляции.
	CorrelationToken() uuid.UUID

	// CommandName возвращает имя команды.
	CommandName() string

	// SubjectName возвращает имя субъекта бизнес-операции.
	SubjectName() string

	// GetValueObjects возвращает словарь объект-значений.
	GetValueObjects() map[string]any
}

// OperationData содержит данные бизнес-операции: агрегат (до) и модель (после).
type OperationData struct {
	// Aggregate — состояние агрегата до выполнения операции.
	Aggregate AnemicModelView

	// Model — состояние модели после выполнения операции.
	Model AnemicModelView
}

// NewOperationData создаёт экземпляр OperationData.
func NewOperationData(aggregate, model AnemicModelView) *OperationData {
	return &OperationData{
		Aggregate: aggregate,
		Model:     model,
	}
}

// GetChangedValueObjects возвращает словарь изменившихся объект-значений.
// Сравнивает объект-значения агрегата (до) и модели (после) и возвращает только различающиеся.
// Ключ, который есть только в агрегате, возвращается со значением nil как маркер удаления.
// Значения сравниваются по содержимому; метод Equal(any) bool может задавать семантическое равенство.
//
// Метод не создаёт снимки значений. Если агрегат и модель используют один и тот же
// изменяемый объект, его изменение видно с обеих сторон и не может быть обнаружено.
// В этом случае вызывающий код должен заранее сохранить независимый снимок агрегата.
func (d *OperationData) GetChangedValueObjects() map[string]any {
	aggregateVOs := d.Aggregate.GetValueObjects()
	modelVOs := d.Model.GetValueObjects()

	// Собираем все ключи
	allKeys := make(map[string]struct{})
	for k := range aggregateVOs {
		allKeys[k] = struct{}{}
	}
	for k := range modelVOs {
		allKeys[k] = struct{}{}
	}

	changed := make(map[string]any)
	for key := range allKeys {
		aggVal, aggOk := aggregateVOs[key]
		modVal, modOk := modelVOs[key]

		switch {
		case !modOk:
			// Явно фиксируем удаление ключа, чтобы оно не выглядело как отсутствие изменений.
			changed[key] = nil
		case !aggOk:
			changed[key] = modVal
		case !valueObjectsEqual(aggVal, modVal):
			changed[key] = modVal
		}
	}

	return changed
}

type valueObjectEqualer interface {
	Equal(other any) bool
}

func valueObjectsEqual(aggregateValue, modelValue any) bool {
	if aggregateValue == nil || modelValue == nil {
		return aggregateValue == nil && modelValue == nil
	}

	aggregateType := reflect.TypeOf(aggregateValue)
	if aggregateType != reflect.TypeOf(modelValue) {
		return false
	}

	// Не вызываем Equal на typed nil: метод может разыменовать nil-указатель.
	if isNilValueObject(aggregateValue) || isNilValueObject(modelValue) {
		return reflect.DeepEqual(aggregateValue, modelValue)
	}

	if aggregateType.Comparable() && aggregateValue == modelValue {
		return true
	}

	if equaler, ok := aggregateValue.(valueObjectEqualer); ok {
		return equaler.Equal(modelValue)
	}

	return reflect.DeepEqual(aggregateValue, modelValue)
}

func isNilValueObject(value any) bool {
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
