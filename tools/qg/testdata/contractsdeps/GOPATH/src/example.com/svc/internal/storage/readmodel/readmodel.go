package readmodel

import (
	"github.com/jackc/pgx/v5" // want `QG-502.*pgx`
)

type OrderReadModel struct { // want `QG-501.*OrderReadModel`
	Version int
	Conn    *pgx.Conn
}

type MethodReadModel struct{} // want `QG-501.*MethodReadModel`

func (MethodReadModel) Version() int { return 0 }

type PointerMethodReadModel struct{} // want `QG-501.*PointerMethodReadModel`

func (*PointerMethodReadModel) Version() int { return 0 }

type OrderDetailsReadModel struct {
	Note string
}

type AliasReadModel = OrderReadModel

type InterfaceReadModel interface {
	Version() int
}

var _ = pgx.Conn{}
