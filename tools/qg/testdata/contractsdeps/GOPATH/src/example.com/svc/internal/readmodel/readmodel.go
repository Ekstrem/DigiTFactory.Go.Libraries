package readmodel

import (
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
}

type MethodReadModel struct{}

func (MethodReadModel) Version() int { return 0 }

type PointerMethodReadModel struct{}

func (*PointerMethodReadModel) Version() int { return 0 }

type OrderDetailsReadModel struct {
	Note  string
	Order *OrderReadModel
}

var _ = uuid.UUID{}
