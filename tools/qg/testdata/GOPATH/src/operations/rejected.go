package operations

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
)

func RawFactory(data *result.OperationData) *result.AggregateResult {
	return result.NewAggregateResultSuccess(data, nil) // want "QG-023.*direct result constructor"
}

func RawComposite(data *result.OperationData) *result.AggregateResult {
	return &result.AggregateResult{OperationData: data} // want "QG-023.*direct result constructor"
}

func RawNew(data *result.OperationData) *result.AggregateResult {
	return new(result.AggregateResult) // want "QG-023.*direct result constructor"
}

func Existing(value *result.AggregateResult) *result.AggregateResult {
	return value // want "QG-017.*direct tacticalpatterns.Commit"
}

func ExistingWithError(value *result.AggregateResult) (*result.AggregateResult, error) {
	return value, nil // want "QG-017.*direct tacticalpatterns.Commit"
}

func IndirectTerminal(old, next *Model) *result.AggregateResult {
	operation := tacticalpatterns.Commit(old, next, nil).WithoutValidation()
	return operation // want "QG-017.*direct tacticalpatterns.Commit"
}

func HiddenTerminal(builder tacticalpatterns.StateValidationBuilder) *result.AggregateResult {
	return builder.ToAggregateResult() // want "QG-017.*direct tacticalpatterns.Commit"
}

func NonTerminalConstructor(data *result.OperationData) {
	value := result.NewAggregateResultException(data, nil, []string{"raw"}) // want "QG-023.*direct result constructor"
	_ = value
}

func ExecutorCallbackCannotHideRawConstructor(executor tacticalpatterns.AggregateExecutor[*Model]) (*result.AggregateResult, error) {
	return executor.Execute(nil, nil, func(model *Model) *result.AggregateResult {
		return &result.AggregateResult{} // want "QG-023.*direct result constructor"
	})
}
