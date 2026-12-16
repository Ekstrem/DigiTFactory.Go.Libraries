package invariants

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type BusinessOperationSpecification interface {
	IsSatisfiedBy(data *result.OperationData) bool
	Reason() string
	DomainResult() result.DomainOperationResult
}
