package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReadRepository — PostgreSQL реализация репозитория чтения Read-моделей.
type ReadRepository[T any] struct {
	pool      *pgxpool.Pool
	tableName string
	logger    *slog.Logger
}

// NewReadRepository создаёт PostgreSQL репозиторий чтения.
func NewReadRepository[T any](pool *pgxpool.Pool, tableName string, logger *slog.Logger) *ReadRepository[T] {
	return &ReadRepository[T]{pool: pool, tableName: tableName, logger: logger}
}

// GetByIDAsync получает Read-модель по идентификатору.
func (r *ReadRepository[T]) GetByIDAsync(ctx context.Context, id uuid.UUID) (T, error) {
	var result T
	table, err := quoteQualifiedTableName(r.tableName)
	if err != nil {
		return result, fmt.Errorf("get read model by id: %w", err)
	}
	if r.pool == nil {
		return result, fmt.Errorf("get read model by id: nil PostgreSQL pool")
	}
	query := fmt.Sprintf(`SELECT "data" FROM %s WHERE "id" = $1`, table)

	var data []byte
	if err := r.pool.QueryRow(ctx, query, id).Scan(&data); err != nil {
		return result, fmt.Errorf("get read model by id: %w", err)
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, fmt.Errorf("unmarshal read model: %w", err)
	}
	return result, nil
}

// GetAllAsync получает страницу Read-моделей, упорядоченную по id.
func (r *ReadRepository[T]) GetAllAsync(ctx context.Context, paging characteristics.Paging) ([]T, error) {
	limit, offset, err := validatePaging(paging)
	if err != nil {
		return nil, err
	}
	table, err := quoteQualifiedTableName(r.tableName)
	if err != nil {
		return nil, fmt.Errorf("get all read models: %w", err)
	}
	if r.pool == nil {
		return nil, fmt.Errorf("get all read models: nil PostgreSQL pool")
	}
	query := fmt.Sprintf(`SELECT "data" FROM %s ORDER BY "id" ASC LIMIT $1 OFFSET $2`, table)

	rows, err := r.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get all read models: %w", err)
	}
	defer rows.Close()
	return scanDocumentRows[T](rows)
}

// CountAsync получает количество Read-моделей.
func (r *ReadRepository[T]) CountAsync(ctx context.Context) (int64, error) {
	table, err := quoteQualifiedTableName(r.tableName)
	if err != nil {
		return 0, fmt.Errorf("count read models: %w", err)
	}
	if r.pool == nil {
		return 0, fmt.Errorf("count read models: nil PostgreSQL pool")
	}
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s`, table)
	var count int64
	if err := r.pool.QueryRow(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("count read models: %w", err)
	}
	return count, nil
}

type documentRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}

func scanDocumentRows[T any](rows documentRows) ([]T, error) {
	var results []T
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, fmt.Errorf("scan read model: %w", err)
		}
		var item T
		if err := json.Unmarshal(data, &item); err != nil {
			return nil, fmt.Errorf("unmarshal read model: %w", err)
		}
		results = append(results, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate read models: %w", err)
	}
	return results, nil
}

func validatePaging(paging characteristics.Paging) (limit, offset int64, err error) {
	if paging == nil {
		return 0, 0, fmt.Errorf("%w: paging is nil", ErrInvalidPaging)
	}
	page, pageSize := paging.Page(), paging.PageSize()
	if page < 1 {
		return 0, 0, fmt.Errorf("%w: page %d is below 1", ErrInvalidPaging, page)
	}
	if pageSize < 1 {
		return 0, 0, fmt.Errorf("%w: page size %d is below 1", ErrInvalidPaging, pageSize)
	}
	page64, size64 := int64(page), int64(pageSize)
	if page64-1 > math.MaxInt64/size64 {
		return 0, 0, fmt.Errorf("%w: offset overflows int64", ErrInvalidPaging)
	}
	return size64, (page64 - 1) * size64, nil
}
