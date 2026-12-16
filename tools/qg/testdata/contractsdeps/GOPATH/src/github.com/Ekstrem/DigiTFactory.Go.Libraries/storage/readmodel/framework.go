package readmodel

import (
	"example.com/svc/internal/application"
	"github.com/jackc/pgx/v5"
)

type FrameworkReadModel struct {
	Version int
	Conn    *pgx.Conn
	Service application.Service
}

var _ = pgx.Conn{}
