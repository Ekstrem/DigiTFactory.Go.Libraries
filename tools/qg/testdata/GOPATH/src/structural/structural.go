// Package structural deliberately does not import invariants.
package structural

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"

type ExceptionSpec struct{}

func (ExceptionSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (ExceptionSpec) Reason() string                           { return "structural exception" }
func (ExceptionSpec) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type SuccessSpec struct{}

func (SuccessSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (SuccessSpec) Reason() string                           { return "structural success" }
func (SuccessSpec) DomainResult() result.DomainOperationResult {
	return result.Success // want "QG-018.*semantic"
}
