package skipped

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type ProductionSpec struct{}

func (ProductionSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (ProductionSpec) Reason() string                           { return "production" }
func (ProductionSpec) DomainResult() result.DomainOperationResult {
	return result.Exception
}
