package accepted

import (
	invariants "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	tacticalpatterns "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
)

type OrderValidator struct{}

func (OrderValidator) ValidateModel(model tacticalpatterns.AnemicModel) bool { return true }
func (OrderValidator) Name() string                                          { return "order" }

type OrderAssertion struct{}

func (*OrderAssertion) IsSatisfiedBy(data *result.OperationData) bool { return true }
func (*OrderAssertion) Reason() string                                { return "" }
func (*OrderAssertion) DomainResult() result.DomainOperationResult    { return result.Exception }

var _ tacticalpatterns.BusinessOperationValidator = OrderValidator{}
var _ invariants.BusinessOperationSpecification = (*OrderAssertion)(nil)

// Rule, Spec, and Specification suffixes require a domain package, which this
// package is not.
type HelperRule struct{}

type HelperSpec struct{}

type HelperSpecification struct{}

// Interfaces themselves are not targets.
type SomeValidator interface {
	ValidateModel(model tacticalpatterns.AnemicModel) bool
}
