package rejected

import (
	lookalikeInvariants "example.com/specinterface/lookalike/invariants"
	lookalikeResult "example.com/specinterface/lookalike/result"
	lookalikeTactical "example.com/specinterface/lookalike/tacticalpatterns"
	exactInvariants "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	tacticalpatterns "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
)

type HelperValidator struct{} // want `QG-016.*HelperValidator`

func (HelperValidator) Validate() bool { return true }

type LookalikeValidator struct{} // want `QG-016.*LookalikeValidator`

func (LookalikeValidator) ValidateModel(model lookalikeTactical.AnemicModel) bool { return true }
func (LookalikeValidator) Name() string                                           { return "lookalike" }

var _ lookalikeTactical.BusinessOperationValidator = LookalikeValidator{}

type LookalikeAssertion struct{} // want `QG-016.*LookalikeAssertion`

func (LookalikeAssertion) IsSatisfiedBy(*lookalikeResult.OperationData) bool { return true }
func (LookalikeAssertion) Reason() string                                    { return "" }
func (LookalikeAssertion) DomainResult() lookalikeResult.DomainOperationResult {
	return 0
}

var _ lookalikeInvariants.BusinessOperationSpecification = LookalikeAssertion{}

type WrongSignatureValidator struct{} // want `QG-016.*WrongSignatureValidator`

func (WrongSignatureValidator) IsSatisfiedBy(*result.OperationData) bool { return true }

type ReferenceValidator struct{}

func (ReferenceValidator) IsSatisfiedBy(*result.OperationData) bool { return true }
func (ReferenceValidator) Reason() string                           { return "" }
func (ReferenceValidator) DomainResult() result.DomainOperationResult {
	return result.Exception
}

var _ exactInvariants.BusinessOperationAssertion = ReferenceValidator{}

type ExactTacticalValidator struct{}

func (ExactTacticalValidator) ValidateModel(model tacticalpatterns.AnemicModel) bool { return true }
func (ExactTacticalValidator) Name() string                                          { return "exact" }

var _ tacticalpatterns.BusinessOperationValidator = ExactTacticalValidator{}

// Interfaces themselves are not targets.
type Validator interface {
	ValidateModel(model lookalikeTactical.AnemicModel) bool
}

type Assertion interface{}
