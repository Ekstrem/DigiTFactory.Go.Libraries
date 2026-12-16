package contracts

import (
	"example.com/svc/internal/storage" // want `QG-502.*storage`
	"github.com/jackc/pgx/v5"          // want `QG-502.*pgx`
)

type OrderReadModel struct { // want `QG-501.*OrderReadModel`
	Version int
	Conn    *pgx.Conn
	Store   storage.Store
}
