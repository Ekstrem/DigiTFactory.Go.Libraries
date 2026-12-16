package repository

import "context"

type ReadRepository[T any] interface {
	GetByID(ctx context.Context, id string) (T, error)
}
