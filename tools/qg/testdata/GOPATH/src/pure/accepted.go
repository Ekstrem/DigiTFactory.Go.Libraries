package pure

import (
	"strings"
	"unicode/utf8"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type Stateless struct{}

func (Stateless) IsSatisfiedBy(data *result.OperationData) bool {
	return data != nil && utf8.ValidString(strings.TrimSpace("value"))
}
func (Stateless) Reason() string { return "stateless" }
func (Stateless) DomainResult() result.DomainOperationResult {
	return result.Exception
}

var _ invariants.BusinessOperationSpecification = Stateless{}

type PointerStateless struct{}

func (*PointerStateless) IsSatisfiedBy(*result.OperationData) bool { return true }
func (*PointerStateless) Reason() string                           { return "pointer" }
func (*PointerStateless) DomainResult() result.DomainOperationResult {
	return result.WithWarnings
}

var _ invariants.BusinessOperationSpecification = (*PointerStateless)(nil)

type UnrelatedState struct {
	Value string
}
