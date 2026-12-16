package skipped

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"

type TestHandler struct{}

func (TestHandler) Build() *tacticalpatterns.Aggregate {
	return tacticalpatterns.NewAggregate(nil)
}
