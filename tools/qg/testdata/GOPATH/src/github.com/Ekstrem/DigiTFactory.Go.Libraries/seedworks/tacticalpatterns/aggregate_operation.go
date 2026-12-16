package tacticalpatterns

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type CommandValidationBuilder struct{}
type StateValidationBuilder struct{}

type AggregateExecutor[T any] struct{}

func (AggregateExecutor[T]) Execute(ctx any, id any, operation func(T) *result.AggregateResult) (*result.AggregateResult, error) {
	return nil, nil
}

func Commit[T any](T, T, any) CommandValidationBuilder { return CommandValidationBuilder{} }

func (CommandValidationBuilder) ValidateCommand(invariants.BusinessOperationSpecification) CommandValidationBuilder {
	return CommandValidationBuilder{}
}
func (CommandValidationBuilder) WithoutCommandValidation() StateValidationBuilder {
	return StateValidationBuilder{}
}
func (CommandValidationBuilder) ValidateState(invariants.BusinessOperationSpecification) StateValidationBuilder {
	return StateValidationBuilder{}
}
func (CommandValidationBuilder) WithoutStateAssertions() *result.AggregateResult { return nil }
func (CommandValidationBuilder) WithoutValidation() *result.AggregateResult      { return nil }
func (StateValidationBuilder) ValidateState(invariants.BusinessOperationSpecification) StateValidationBuilder {
	return StateValidationBuilder{}
}
func (StateValidationBuilder) ToAggregateResult() *result.AggregateResult      { return nil }
func (StateValidationBuilder) WithoutStateAssertions() *result.AggregateResult { return nil }
