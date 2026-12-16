package tacticalpatterns

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type AnemicModel interface {
	characteristics.HasGuidKey
	characteristics.HasInt64Version
	characteristics.CommandSubject
	characteristics.HasGuidCorrelationToken
	characteristics.HasValueObjects
	result.AnemicModelView
}
