package skipped

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type TestOnlySpec struct{}

func (TestOnlySpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (TestOnlySpec) Reason() string                           { return "test" }
func (TestOnlySpec) DomainResult() result.DomainOperationResult {
	return result.Success
}
