package clean

import tacticalpatterns "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"

var _ tacticalpatterns.Aggregate

func FrameworkAggregate() tacticalpatterns.Aggregate {
	return tacticalpatterns.Aggregate{Operations: map[string]any{}}
}
