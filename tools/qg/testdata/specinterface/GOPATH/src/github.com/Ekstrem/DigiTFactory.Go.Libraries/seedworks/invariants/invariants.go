package invariants

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type BusinessOperationSpecification interface {
	IsSatisfiedBy(data *result.OperationData) bool
	Reason() string
	DomainResult() result.DomainOperationResult
}

type BusinessOperationAssertion interface {
	BusinessOperationSpecification
}

type BusinessOperationValidatorSpec interface {
	BusinessOperationSpecification
}

// FrameworkAssertion intentionally looks like a violating consumer target so
// the framework-package skip is exercised by the analyzer tests.
type FrameworkAssertion struct{}
