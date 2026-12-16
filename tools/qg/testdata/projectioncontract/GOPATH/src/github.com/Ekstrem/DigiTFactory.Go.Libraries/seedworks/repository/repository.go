package repository

import "context"

type ReadModelStore[T any] interface {
	UpsertAsync(ctx context.Context, model T) error
}
