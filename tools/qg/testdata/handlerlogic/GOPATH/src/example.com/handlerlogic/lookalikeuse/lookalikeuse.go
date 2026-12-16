package lookalikeuse

import "example.com/handlerlogic/lookalike/tacticalpatterns"

type LookalikeFactoryHandler struct{}

func (LookalikeFactoryHandler) Build() *tacticalpatterns.Aggregate {
	return tacticalpatterns.NewAggregate(nil)
}
