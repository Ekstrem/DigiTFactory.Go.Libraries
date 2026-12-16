package contracts

import (
	"example.com/svc/internal/application" // want `QG-502.*application`

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/domain"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
	"github.com/google/uuid"
)

type OrderReadModel struct {
	Version    int
	CustomerID uuid.UUID
	Entity     domain.Entity
	Result     result.Result
	Registry   serialization.Registry
	Service    application.Service
}
