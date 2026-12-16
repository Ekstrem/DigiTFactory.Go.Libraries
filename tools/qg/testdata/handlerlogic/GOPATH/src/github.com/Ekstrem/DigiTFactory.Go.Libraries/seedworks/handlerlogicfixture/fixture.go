package handlerlogicfixture

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"

type FixtureHandler struct{}

func (FixtureHandler) Build() *tacticalpatterns.Aggregate {
	return tacticalpatterns.NewAggregate(nil)
}

type FixtureValidator struct{}

type ValidatorHandler struct {
	validator FixtureValidator
}
