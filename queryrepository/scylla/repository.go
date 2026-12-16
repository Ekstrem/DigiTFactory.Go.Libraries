package scylla

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

// ReadRepository is a ScyllaDB/Cassandra read repository scoped to one model
// type. It implements seedworks/repository.ReadRepository[T].
type ReadRepository[T any] struct {
	session   cqlSession
	opts      Options
	modelType string
	logger    *slog.Logger
}

// NewReadRepository creates a context-aware read repository.
func NewReadRepository[T any](session *gocql.Session, opts Options, modelType string, logger *slog.Logger) *ReadRepository[T] {
	return newReadRepository[T](wrapSession(session), opts, modelType, logger)
}

func newReadRepository[T any](session cqlSession, opts Options, modelType string, logger *slog.Logger) *ReadRepository[T] {
	return &ReadRepository[T]{session: session, opts: opts, modelType: modelType, logger: logger}
}

// GetByIDAsync gets a read model by its complete physical key (model_type, id).
// A missing row wraps gocql.ErrNotFound, so errors.Is can be used.
func (r *ReadRepository[T]) GetByIDAsync(ctx context.Context, id uuid.UUID) (T, error) {
	var result T
	if err := checkContext(ctx); err != nil {
		return result, fmt.Errorf("scylla get by id: %w", err)
	}
	_, table, err := r.configuration()
	if err != nil {
		return result, fmt.Errorf("scylla get by id: %w", err)
	}
	statement := fmt.Sprintf(`SELECT data FROM %s WHERE model_type = ? AND id = ?`, table)
	var data *string
	if err := r.session.Query(statement, r.modelType, cqlUUID(id)).WithContext(ctx).Scan(&data); err != nil {
		return result, fmt.Errorf("scylla get by id: %w", err)
	}
	result, err = decodeModel[T](data)
	if err != nil {
		var zero T
		return zero, fmt.Errorf("scylla get by id: %w", err)
	}
	return result, nil
}

// GetAllAsync implements the shared numbered-paging contract, but numbered
// offsets are deliberately unsupported by Cassandra/Scylla. It always returns
// ErrNumberedPagingUnsupported for otherwise valid input and never substitutes
// a silently truncated first page. Use GetPageAsync instead.
func (r *ReadRepository[T]) GetAllAsync(ctx context.Context, paging characteristics.Paging) ([]T, error) {
	if err := checkContext(ctx); err != nil {
		return nil, fmt.Errorf("scylla get all: %w", err)
	}
	if paging == nil || paging.Page() < 1 || paging.PageSize() < 1 {
		return nil, fmt.Errorf("scylla get all: %w: page and page size must be positive", ErrInvalidPaging)
	}
	return nil, fmt.Errorf("scylla get all: %w", ErrNumberedPagingUnsupported)
}

// GetPageAsync returns only the current native driver page. PageState is always
// set on the gocql query (including nil for the first page), which disables
// automatic page fetching and prevents hidden I/O or partial-success results.
func (r *ReadRepository[T]) GetPageAsync(ctx context.Context, request PageRequest) (Page[T], error) {
	if err := checkContext(ctx); err != nil {
		return Page[T]{}, fmt.Errorf("scylla get page: %w", err)
	}
	opts, table, err := r.configuration()
	if err != nil {
		return Page[T]{}, fmt.Errorf("scylla get page: %w", err)
	}
	pageSize := request.PageSize
	if pageSize == 0 {
		pageSize = opts.PageSize
	}
	if pageSize < 1 {
		return Page[T]{}, fmt.Errorf("scylla get page: %w: page size %d", ErrInvalidPaging, pageSize)
	}

	statement := fmt.Sprintf(`SELECT data FROM %s WHERE model_type = ? ORDER BY id ASC`, table)
	iter := r.session.Query(statement, r.modelType).
		WithContext(ctx).
		PageSize(pageSize).
		PageState(bytes.Clone(request.PageState)).
		Iter()

	var items []T
	for {
		var data *string
		if !iter.Scan(&data) {
			break
		}
		item, err := decodeModel[T](data)
		if err != nil {
			if closeErr := iter.Close(); closeErr != nil {
				err = errors.Join(err, closeErr)
			}
			return Page[T]{}, fmt.Errorf("scylla get page: %w", err)
		}
		items = append(items, item)
	}
	nextState := bytes.Clone(iter.PageState())
	if err := iter.Close(); err != nil {
		return Page[T]{}, fmt.Errorf("scylla get page: %w", err)
	}
	return Page[T]{Items: items, NextPageState: nextState}, nil
}

// CountAsync returns the exact COUNT(*) for this model_type partition. Driver
// errors return zero and are wrapped; no approximate or partial count is used.
func (r *ReadRepository[T]) CountAsync(ctx context.Context) (int64, error) {
	if err := checkContext(ctx); err != nil {
		return 0, fmt.Errorf("scylla count: %w", err)
	}
	_, table, err := r.configuration()
	if err != nil {
		return 0, fmt.Errorf("scylla count: %w", err)
	}
	statement := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE model_type = ?`, table)
	var count int64
	if err := r.session.Query(statement, r.modelType).WithContext(ctx).Scan(&count); err != nil {
		return 0, fmt.Errorf("scylla count: %w", err)
	}
	return count, nil
}

func (r *ReadRepository[T]) configuration() (Options, string, error) {
	if r == nil || r.session == nil {
		return Options{}, "", fmt.Errorf("%w: nil repository or session", ErrInvalidOptions)
	}
	if r.modelType == "" {
		return Options{}, "", fmt.Errorf("%w: model type is empty", ErrInvalidOptions)
	}
	opts, err := normalizeOptions(r.opts)
	if err != nil {
		return Options{}, "", err
	}
	table, err := qualifiedTableName(opts)
	if err != nil {
		return Options{}, "", err
	}
	return opts, table, nil
}

func decodeModel[T any](data *string) (T, error) {
	var result T
	if data == nil {
		return result, ErrNullData
	}
	if err := json.Unmarshal([]byte(*data), &result); err != nil {
		return result, fmt.Errorf("unmarshal read model: %w", err)
	}
	return result, nil
}

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	return ctx.Err()
}
