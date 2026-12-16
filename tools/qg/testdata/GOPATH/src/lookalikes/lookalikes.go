package lookalikes

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	other "otherresult"
)

type OtherPackageLookalike struct{}

func (OtherPackageLookalike) IsSatisfiedBy(*other.OperationData) bool { return true }
func (OtherPackageLookalike) Reason() string                          { return "other" }
func (OtherPackageLookalike) DomainResult() other.DomainOperationResult {
	return other.Exception
}

type MultipleResultLookalike struct{}

func (MultipleResultLookalike) IsSatisfiedBy(*result.OperationData) bool { return true }
func (MultipleResultLookalike) Reason() string                           { return "multiple" }
func (MultipleResultLookalike) DomainResult() (result.DomainOperationResult, result.DomainOperationResult) {
	return result.Exception, result.WithWarnings
}

const Success = result.Exception

type LocalNameLookalike struct{}

func (LocalNameLookalike) IsSatisfiedBy(*result.OperationData) bool { return true }
func (LocalNameLookalike) Reason() string                           { return "local name" }
func (LocalNameLookalike) DomainResult() string {
	return "result.Success"
}
