package specs

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type SuccessSpec struct{}

func (SuccessSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (SuccessSpec) Reason() string                           { return "success" }
func (SuccessSpec) DomainResult() result.DomainOperationResult {
	return result.Success // want "QG-018.*semantic"
}

var _ invariants.BusinessOperationSpecification = SuccessSpec{}

type UnknownSpec struct{}

func (UnknownSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (UnknownSpec) Reason() string                           { return "unknown" }
func (UnknownSpec) DomainResult() result.DomainOperationResult {
	return result.Unknown // want "QG-018.*semantic"
}

var _ invariants.BusinessOperationSpecification = UnknownSpec{}

type FieldSpec struct {
	domainResult result.DomainOperationResult
}

func (FieldSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (FieldSpec) Reason() string                           { return "field" }
func (s FieldSpec) DomainResult() result.DomainOperationResult {
	return s.domainResult // want "QG-018.*semantic"
}

var _ invariants.BusinessOperationSpecification = FieldSpec{}

func dynamicResult() result.DomainOperationResult { return result.Exception }

type DynamicSpec struct{}

func (DynamicSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (DynamicSpec) Reason() string                           { return "dynamic" }
func (DynamicSpec) DomainResult() result.DomainOperationResult {
	return dynamicResult() // want "QG-018.*semantic"
}

var _ invariants.BusinessOperationSpecification = DynamicSpec{}

type ConditionalSpec struct {
	exceptional bool
}

func (ConditionalSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (ConditionalSpec) Reason() string                           { return "conditional" }
func (s ConditionalSpec) DomainResult() result.DomainOperationResult { // want "QG-018.*semantic"
	if s.exceptional {
		return result.Exception
	}
	return result.WithWarnings
}

var _ invariants.BusinessOperationSpecification = ConditionalSpec{}

type BareReturnSpec struct{}

func (BareReturnSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (BareReturnSpec) Reason() string                           { return "bare" }
func (BareReturnSpec) DomainResult() (value result.DomainOperationResult) {
	return // want "QG-018.*semantic"
}

var _ invariants.BusinessOperationSpecification = BareReturnSpec{}

type PointerSuccessSpec struct{}

func (*PointerSuccessSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (*PointerSuccessSpec) Reason() string                           { return "pointer success" }
func (*PointerSuccessSpec) DomainResult() result.DomainOperationResult {
	return result.Success // want "QG-018.*semantic"
}

var _ invariants.BusinessOperationSpecification = (*PointerSuccessSpec)(nil)

const Exception = result.Exception

type LocalConstantSpec struct{}

func (LocalConstantSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (LocalConstantSpec) Reason() string                           { return "local constant" }
func (LocalConstantSpec) DomainResult() result.DomainOperationResult {
	return Exception // want "QG-018.*semantic"
}

var _ invariants.BusinessOperationSpecification = LocalConstantSpec{}

type NoBodySpec struct{}

func (NoBodySpec) IsSatisfiedBy(*result.OperationData) bool   { return true }
func (NoBodySpec) Reason() string                             { return "no body" }
func (NoBodySpec) DomainResult() result.DomainOperationResult // want "QG-018.*semantic.*body is unavailable"

var _ invariants.BusinessOperationSpecification = NoBodySpec{}

type ResultOnly struct{}

func (ResultOnly) DomainResult() result.DomainOperationResult {
	return result.Success // want "QG-018.*semantic"
}

type PromotedSpec struct {
	ResultOnly
}

func (PromotedSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (PromotedSpec) Reason() string                           { return "promoted" }

var _ invariants.BusinessOperationSpecification = PromotedSpec{}
