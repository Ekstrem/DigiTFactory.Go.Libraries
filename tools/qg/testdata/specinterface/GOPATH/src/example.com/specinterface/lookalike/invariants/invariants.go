package invariants

import "example.com/specinterface/lookalike/result"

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
