package repository

import (
	"context"

	"github.com/google/uuid"
)

type ReadModel struct {
	ID uuid.UUID
}

type IReadRepository[T any] interface {
	GetByID(ctx context.Context, id uuid.UUID) (T, error)
}
