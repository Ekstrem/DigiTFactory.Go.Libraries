package scylla

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

// LegacyReadRepository preserves the original no-context method signatures.
// New code should use ReadRepository[T] and pass a caller context.
type LegacyReadRepository[T any] struct {
	repository *ReadRepository[T]
}

// NewLegacyReadRepository creates an adapter with the original constructor
// arguments and no-context GetByIDAsync/GetAllAsync/CountAsync methods.
func NewLegacyReadRepository[T any](session *gocql.Session, opts Options, modelType string, logger *slog.Logger) *LegacyReadRepository[T] {
	return newLegacyReadRepository[T](wrapSession(session), opts, modelType, logger)
}

func newLegacyReadRepository[T any](session cqlSession, opts Options, modelType string, logger *slog.Logger) *LegacyReadRepository[T] {
	return &LegacyReadRepository[T]{repository: newReadRepository[T](session, opts, modelType, logger)}
}

// GetByIDAsync preserves the original signature using context.Background().
func (r *LegacyReadRepository[T]) GetByIDAsync(id uuid.UUID) (T, error) {
	if r == nil {
		var zero T
		return zero, fmt.Errorf("scylla legacy get by id: %w: nil adapter", ErrInvalidOptions)
	}
	return r.repository.GetByIDAsync(context.Background(), id)
}

// GetAllAsync preserves the original "all rows" behavior, unlike the
// deliberately unsupported numbered ReadRepository.GetAllAsync. pageSize is a
// driver page size, not a result limit; every page is read. Any later-page error
// returns nil rather than a partially successful result.
func (r *LegacyReadRepository[T]) GetAllAsync(pageSize int) ([]T, error) {
	if r == nil {
		return nil, fmt.Errorf("scylla legacy get all: %w: nil adapter", ErrInvalidOptions)
	}
	var all []T
	request := PageRequest{PageSize: pageSize}
	var previousState []byte
	for {
		page, err := r.repository.GetPageAsync(context.Background(), request)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Items...)
		if len(page.NextPageState) == 0 {
			return all, nil
		}
		if bytes.Equal(previousState, page.NextPageState) {
			return nil, fmt.Errorf("scylla legacy get all: %w: repeated paging state", ErrInvalidPaging)
		}
		previousState = bytes.Clone(page.NextPageState)
		request.PageState = page.NextPageState
	}
}

// CountAsync preserves the original signature using context.Background().
func (r *LegacyReadRepository[T]) CountAsync() (int64, error) {
	if r == nil {
		return 0, fmt.Errorf("scylla legacy count: %w: nil adapter", ErrInvalidOptions)
	}
	return r.repository.CountAsync(context.Background())
}

// LegacyReadModelStore preserves the original id+model, no-context API. It is
// unversioned and last-writer-wins; DeleteAsync is a physical delete with no
// late-replay protection.
type LegacyReadModelStore struct {
	core *storeCore
}

// NewLegacyReadModelStore creates the original untyped store adapter.
func NewLegacyReadModelStore(session *gocql.Session, opts Options, modelType string, logger *slog.Logger) *LegacyReadModelStore {
	return newLegacyReadModelStore(wrapSession(session), opts, modelType, logger)
}

func newLegacyReadModelStore(session cqlSession, opts Options, modelType string, logger *slog.Logger) *LegacyReadModelStore {
	return &LegacyReadModelStore{core: &storeCore{session: session, opts: opts, modelType: modelType, logger: logger}}
}

// UpsertAsync preserves the original signature using context.Background().
func (s *LegacyReadModelStore) UpsertAsync(id uuid.UUID, model any) error {
	return s.UpsertAsyncContext(context.Background(), id, model)
}

// UpsertAsyncContext is the context-aware untyped adapter variant.
func (s *LegacyReadModelStore) UpsertAsyncContext(ctx context.Context, id uuid.UUID, model any) error {
	if err := checkContext(ctx); err != nil {
		return fmt.Errorf("scylla legacy upsert: %w", err)
	}
	if s == nil || s.core == nil {
		return fmt.Errorf("scylla legacy upsert: %w: nil adapter", ErrInvalidOptions)
	}
	_, table, err := s.core.configuration()
	if err != nil {
		return fmt.Errorf("scylla legacy upsert: %w", err)
	}
	data, err := json.Marshal(model)
	if err != nil {
		return fmt.Errorf("marshal read model: %w", err)
	}
	return s.core.upsertUnversioned(ctx, table, id, string(data))
}

// DeleteAsync preserves the original signature using context.Background().
func (s *LegacyReadModelStore) DeleteAsync(id uuid.UUID) error {
	return s.DeleteAsyncContext(context.Background(), id)
}

// DeleteAsyncContext is the context-aware untyped adapter variant.
func (s *LegacyReadModelStore) DeleteAsyncContext(ctx context.Context, id uuid.UUID) error {
	if err := checkContext(ctx); err != nil {
		return fmt.Errorf("scylla legacy delete: %w", err)
	}
	if s == nil || s.core == nil {
		return fmt.Errorf("scylla legacy delete: %w: nil adapter", ErrInvalidOptions)
	}
	_, table, err := s.core.configuration()
	if err != nil {
		return fmt.Errorf("scylla legacy delete: %w", err)
	}
	return s.core.delete(ctx, table, id)
}
