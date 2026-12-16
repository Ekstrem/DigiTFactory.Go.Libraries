package pureskip

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type TestState struct{ Value string }

func (TestState) IsSatisfiedBy(*result.OperationData) bool { return true }
func (TestState) Reason() string                           { return "test" }
func (TestState) DomainResult() result.DomainOperationResult {
	return result.Exception
}
