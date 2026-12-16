package specs

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type ExceptionSpec struct{}

func (ExceptionSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (ExceptionSpec) Reason() string                           { return "exception" }
func (ExceptionSpec) DomainResult() result.DomainOperationResult {
	return result.Exception
}

var _ invariants.BusinessOperationSpecification = ExceptionSpec{}

type WarningsSpec struct{}

func (WarningsSpec) IsSatisfiedBy(*result.OperationData) bool { return false }
func (WarningsSpec) Reason() string                           { return "warning" }
func (WarningsSpec) DomainResult() result.DomainOperationResult {
	return result.WithWarnings
}

var _ invariants.BusinessOperationSpecification = WarningsSpec{}

type PointerExceptionSpec struct{}

func (*PointerExceptionSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (*PointerExceptionSpec) Reason() string                           { return "pointer" }
func (*PointerExceptionSpec) DomainResult() result.DomainOperationResult {
	return result.Exception
}

var _ invariants.BusinessOperationSpecification = (*PointerExceptionSpec)(nil)

type ResultAlias = result.DomainOperationResult

type AliasResultSpec struct{}

func (AliasResultSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (AliasResultSpec) Reason() string                           { return "alias" }
func (AliasResultSpec) DomainResult() ResultAlias {
	return result.Exception
}

var _ invariants.BusinessOperationSpecification = AliasResultSpec{}
