package invariants

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

// ValidateCommand выполняет валидацию бизнес-операции через набор спецификаций.
// DomainResult определяет severity невыполненной спецификации: Exception или WithWarnings.
// Сначала проверяются утверждения (assertions), затем предупреждения (validators).
// Nil-спецификация считается невыполненным утверждением с причиной "specification is nil".
// Возвращает соответствующий результат: Exception, WithWarnings или Success.
func ValidateCommand(
	data *result.OperationData,
	bc definition.BoundedContextDescription,
	specifications ...BusinessOperationSpecification,
) *result.AggregateResult {
	// Разделяем assertions и validators.
	var assertions []BusinessOperationSpecification
	var validators []BusinessOperationSpecification

	// DomainResult задаёт severity невыполненной спецификации. Проверка через
	// BusinessOperationAssertion невозможна: его method set совпадает с method set
	// BusinessOperationSpecification, поэтому ему удовлетворяет любая спецификация.
	for _, spec := range specifications {
		if specificationFailureLevel(spec) == result.Exception {
			assertions = append(assertions, spec)
		} else {
			validators = append(validators, spec)
		}
	}

	// Проверяем assertions (ошибки — операция невозможна)
	if len(assertions) > 0 {
		v := NewSpecificationValidator(data, assertions...)
		if !v.Result() {
			reasons := failedReasons(v, result.Exception)
			return result.NewAggregateResultException(data, bc, reasons)
		}
	}

	// Проверяем validators (предупреждения — операция возможна, но с замечаниями)
	if len(validators) > 0 {
		v := NewSpecificationValidator(data, validators...)
		if !v.Result() {
			reasons := failedReasons(v, result.WithWarnings)
			return result.NewAggregateResultWithWarnings(data, bc, reasons)
		}
	}

	return result.NewAggregateResultSuccess(data, bc)
}

func failedReasons(v *SpecificationValidator, level result.DomainOperationResult) []string {
	var reasons []string
	for _, failure := range v.Failures() {
		if normalizedFailureLevel(failure.DomainResult) == level {
			reasons = append(reasons, failure.Reason)
		}
	}
	return reasons
}

func specificationFailureLevel(spec BusinessOperationSpecification) result.DomainOperationResult {
	if isNilSpecification(spec) {
		return result.Exception
	}
	return normalizedFailureLevel(spec.DomainResult())
}

func normalizedFailureLevel(level result.DomainOperationResult) result.DomainOperationResult {
	if level == result.WithWarnings {
		return result.WithWarnings
	}

	// Exception и неизвестные severity fail closed: невыполненная спецификация
	// не должна быть проигнорирована или превратиться в успешный результат.
	return result.Exception
}
