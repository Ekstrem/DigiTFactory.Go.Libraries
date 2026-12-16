package operations

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
)

type Model struct{}

type First struct{}

func (First) IsSatisfiedBy(*result.OperationData) bool { return true }
func (First) Reason() string                           { return "first" }
func (First) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type InputAware struct{ value string }

func (InputAware) IsSatisfiedBy(*result.OperationData) bool { return true }
func (InputAware) Reason() string                           { return "input" }
func (InputAware) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type Second struct{}

func (Second) IsSatisfiedBy(*result.OperationData) bool { return true }
func (Second) Reason() string                           { return "second" }
func (Second) DomainResult() result.DomainOperationResult {
	return result.WithWarnings
}

func CanonicalCommand(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		ValidateCommand(First{}).
		WithoutStateAssertions()
}

func CanonicalState(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		WithoutCommandValidation().
		ValidateState(First{}).
		ToAggregateResult()
}

func CanonicalWithoutRules(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).WithoutValidation()
}

func CanonicalExplicitEmptyStages(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		WithoutCommandValidation().
		WithoutStateAssertions()
}

func DynamicSpecification(old, next *Model, specification invariants.BusinessOperationSpecification) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		ValidateCommand(specification).
		ValidateCommand(specification).
		WithoutStateAssertions()
}

func SameTypeInDifferentStages(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		ValidateCommand(First{}).
		ValidateState(First{}).
		ToAggregateResult()
}

func InputAwareInstancesAreNotStaticDuplicates(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		ValidateCommand(InputAware{value: "first"}).
		ValidateCommand(InputAware{value: "second"}).
		WithoutStateAssertions()
}

func ExecutorPassThrough(executor tacticalpatterns.AggregateExecutor[*Model], old *Model) (*result.AggregateResult, error) {
	return executor.Execute(nil, nil, func(model *Model) *result.AggregateResult {
		return CanonicalWithoutRules(model, old)
	})
}

func Unrelated(value string) string { return value }
