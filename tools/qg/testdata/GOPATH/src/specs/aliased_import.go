package specs

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	res "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type AliasedImportSpec struct{}

func (AliasedImportSpec) IsSatisfiedBy(*res.OperationData) bool { return true }
func (AliasedImportSpec) Reason() string                        { return "aliased import" }
func (AliasedImportSpec) DomainResult() res.DomainOperationResult {
	return (res.WithWarnings)
}

var _ invariants.BusinessOperationSpecification = AliasedImportSpec{}
