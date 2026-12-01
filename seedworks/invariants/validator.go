package invariants

import (
	"reflect"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

const nilSpecificationReason = "specification is nil"

type specificationValidation struct {
	specification BusinessOperationSpecification
	satisfied     bool
}

// SpecificationFailure описывает невыполненную спецификацию.
type SpecificationFailure struct {
	Reason       string
	DomainResult result.DomainOperationResult
}

// SpecificationValidator — служебная структура валидирования операций.
type SpecificationValidator struct {
	validations []specificationValidation
}

// NewSpecificationValidator создаёт валидатор из набора спецификаций и данных операции.
func NewSpecificationValidator(
	data *result.OperationData,
	specifications ...BusinessOperationSpecification,
) *SpecificationValidator {
	validations := make([]specificationValidation, 0, len(specifications))
	for _, spec := range specifications {
		validation := specificationValidation{specification: spec}
		if !isNilSpecification(spec) {
			validation.satisfied = spec.IsSatisfiedBy(data)
		}
		validations = append(validations, validation)
	}
	return &SpecificationValidator{validations: validations}
}

// Result возвращает true, если все спецификации выполнены.
func (v *SpecificationValidator) Result() bool {
	for _, validation := range v.validations {
		if !validation.satisfied {
			return false
		}
	}
	return true
}

// Failures возвращает невыполненные спецификации в исходном порядке.
// Повторяющиеся причины сохраняются.
func (v *SpecificationValidator) Failures() []SpecificationFailure {
	failures := make([]SpecificationFailure, 0)
	for _, validation := range v.validations {
		if validation.satisfied {
			continue
		}
		if isNilSpecification(validation.specification) {
			failures = append(failures, SpecificationFailure{
				Reason:       nilSpecificationReason,
				DomainResult: result.Exception,
			})
			continue
		}
		failures = append(failures, SpecificationFailure{
			Reason:       validation.specification.Reason(),
			DomainResult: validation.specification.DomainResult(),
		})
	}
	return failures
}

// GetFailedValidatorsReasons возвращает причины непройденных спецификаций.
// Метод сохранён для совместимости. Для сохранения порядка и дубликатов используйте Failures.
func (v *SpecificationValidator) GetFailedValidatorsReasons() map[string]result.DomainOperationResult {
	failures := v.Failures()
	failed := make(map[string]result.DomainOperationResult, len(failures))
	for _, failure := range failures {
		failed[failure.Reason] = failure.DomainResult
	}
	return failed
}

func isNilSpecification(spec BusinessOperationSpecification) bool {
	if spec == nil {
		return true
	}

	value := reflect.ValueOf(spec)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
