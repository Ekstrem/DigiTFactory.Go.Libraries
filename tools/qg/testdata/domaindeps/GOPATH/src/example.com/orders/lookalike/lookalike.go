package lookalike

import (
	lookalike "example.com/lookalike/tacticalpatterns"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5"
)

type Order struct{}

func (Order) ID() uuid.UUID { return uuid.Nil }

var _ lookalike.AnemicModel = Order{}
