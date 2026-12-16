package operations

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
)

func DuplicateCommand(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		ValidateCommand(First{}).
		ValidateCommand(&First{}). // want "QG-025.*command.*First"
		WithoutStateAssertions()
}

func DuplicateState(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		WithoutCommandValidation().
		ValidateState(First{}).
		ValidateState(First{}). // want "QG-025.*state.*First"
		ToAggregateResult()
}

func firstFactory() First { return First{} }

func DuplicateFactoryResult(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		ValidateCommand(firstFactory()).
		ValidateCommand(firstFactory()). // want "QG-025.*command.*First"
		WithoutStateAssertions()
}

func ThreeDuplicatesProduceOneDiagnosticPerRepeatedType(old, next *Model) *result.AggregateResult {
	return tacticalpatterns.Commit(old, next, nil).
		ValidateCommand(First{}).
		ValidateCommand(First{}). // want "QG-025.*command.*First"
		ValidateCommand(First{}).
		WithoutStateAssertions()
}
