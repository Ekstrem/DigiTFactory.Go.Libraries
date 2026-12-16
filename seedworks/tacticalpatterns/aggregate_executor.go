package tacticalpatterns

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"github.com/google/uuid"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

var (
	// ErrNilAggregateRepository указывает, что репозиторий анемичных моделей не задан.
	ErrNilAggregateRepository = errors.New("tacticalpatterns: aggregate repository is nil")

	// ErrNilEmptyModelFactory указывает, что фабрика пустой модели не задана.
	ErrNilEmptyModelFactory = errors.New("tacticalpatterns: empty model factory is nil")

	// ErrNilPublishFunc указывает, что функция публикации доменных событий не задана.
	ErrNilPublishFunc = errors.New("tacticalpatterns: publish function is nil")

	// ErrNilAggregateOperation указывает, что бизнес-операция агрегата не задана.
	ErrNilAggregateOperation = errors.New("tacticalpatterns: aggregate operation is nil")

	// ErrNilAggregateResult указывает, что бизнес-операция вернула nil-результат.
	ErrNilAggregateResult = errors.New("tacticalpatterns: aggregate operation result is nil")

	// ErrNilAggregateModel указывает, что репозиторий или фабрика вернули nil-модель.
	ErrNilAggregateModel = errors.New("tacticalpatterns: aggregate model is nil")
)

// EmptyModelFactory создаёт пустую анемичную модель для агрегата без сохранённых версий.
type EmptyModelFactory[T AnemicModel] func(uuid.UUID) T

// PublishFunc синхронно публикует доменное событие.
// Возврат из функции означает завершение попытки публикации; ошибка должна
// содержать причину сбоя и может сохранять ошибку контекста через errors.Is.
type PublishFunc func(context.Context, *events.DomainEvent) error

// AggregateExecutor загружает актуальную модель, выполняет бизнес-операцию и
// синхронно публикует событие для результатов Success и WithWarnings.
//
// Executor не хранит изменяемое состояние текущего выполнения. Его зависимости
// задаются один раз конструктором, поэтому отдельные вызовы Execute не используют
// общий результат или событие. Конкурентная безопасность самих зависимостей
// остаётся ответственностью их реализаций.
type AggregateExecutor[T AnemicModel] struct {
	repository        repository.AnemicModelRepository[T]
	emptyModelFactory EmptyModelFactory[T]
	publish           PublishFunc
}

// NewAggregateExecutor создаёт исполнитель операций агрегата и проверяет все зависимости.
func NewAggregateExecutor[T AnemicModel](
	modelRepository repository.AnemicModelRepository[T],
	emptyModelFactory EmptyModelFactory[T],
	publish PublishFunc,
) (*AggregateExecutor[T], error) {
	if isNilAggregateExecutorValue(modelRepository) {
		return nil, ErrNilAggregateRepository
	}
	if emptyModelFactory == nil {
		return nil, ErrNilEmptyModelFactory
	}
	if publish == nil {
		return nil, ErrNilPublishFunc
	}

	return &AggregateExecutor[T]{
		repository:        modelRepository,
		emptyModelFactory: emptyModelFactory,
		publish:           publish,
	}, nil
}

// Execute выполняет operation над последней версией модели агрегата.
// Последняя версия выбирается по Version, а не по порядку элементов репозитория.
// Для пустого стрима используется EmptyModelFactory с переданным идентификатором.
//
// Exception возвращается как доменный результат без публикации. Success и
// WithWarnings преобразуются в событие через NewDomainEventFromResultChecked;
// Execute вызывает PublishFunc напрямую и ждёт её завершения. При ошибках
// инфраструктуры, отмене контекста или некорректном результате возвращается
// nil-результат и ошибка, сохраняющая исходную причину через %w/errors.Is.
func (e *AggregateExecutor[T]) Execute(
	ctx context.Context,
	id uuid.UUID,
	operation func(T) *result.AggregateResult,
) (*result.AggregateResult, error) {
	if operation == nil {
		return nil, ErrNilAggregateOperation
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("tacticalpatterns: execute aggregate %s: %w", id, err)
	}

	models, err := e.repository.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("tacticalpatterns: load aggregate %s: %w", id, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("tacticalpatterns: load aggregate %s: %w", id, err)
	}

	actedOn, err := e.selectActedOnModel(id, models)
	if err != nil {
		return nil, err
	}

	operationResult := operation(actedOn)
	if isNilAggregateExecutorValue(operationResult) {
		return nil, ErrNilAggregateResult
	}

	if operationResult.ResultStatus == result.Exception {
		return operationResult, nil
	}
	if operationResult.ResultStatus != result.Success && operationResult.ResultStatus != result.WithWarnings {
		return nil, fmt.Errorf(
			"tacticalpatterns: aggregate %s returned unsupported operation status %d",
			id,
			operationResult.ResultStatus,
		)
	}

	event, err := events.NewDomainEventFromResultChecked(operationResult)
	if err != nil {
		return nil, fmt.Errorf("tacticalpatterns: create domain event for aggregate %s: %w", id, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("tacticalpatterns: publish domain event for aggregate %s: %w", id, err)
	}
	if err := e.publish(ctx, event); err != nil {
		return nil, fmt.Errorf("tacticalpatterns: publish domain event for aggregate %s: %w", id, err)
	}

	return operationResult, nil
}

func (e *AggregateExecutor[T]) selectActedOnModel(id uuid.UUID, models []T) (T, error) {
	var actedOn T
	if len(models) == 0 {
		actedOn = e.emptyModelFactory(id)
		if isNilAggregateExecutorValue(actedOn) {
			return actedOn, fmt.Errorf("%w: empty model factory returned nil for aggregate %s", ErrNilAggregateModel, id)
		}
		return actedOn, nil
	}

	selected := false
	for index, candidate := range models {
		if isNilAggregateExecutorValue(candidate) {
			return actedOn, fmt.Errorf("%w: repository stream contains nil at index %d", ErrNilAggregateModel, index)
		}
		if !selected || candidate.Version() > actedOn.Version() {
			actedOn = candidate
			selected = true
		}
	}
	return actedOn, nil
}

func isNilAggregateExecutorValue(value any) bool {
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
