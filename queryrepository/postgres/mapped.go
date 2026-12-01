package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RowScanner is implemented by pgx.Row and pgx.Rows. ReadModelMapping.Scan
// must scan exactly ID, Version, and Columns.Values in that order.
type RowScanner interface {
	Scan(dest ...any) error
}

// ColumnMapping names the physical columns of an EF-style or other columnar
// table. ID must have a unique constraint for the versioned upsert. Values
// contains only payload columns; ID and Version are supplied separately.
type ColumnMapping struct {
	ID      string
	Version string
	Values  []string
}

// ReadModelMapping explicitly maps T without reflection.
//
// ID and Version provide the write key/version. Bind returns values for
// Columns.Values in exactly that order. Scan reads ID, Version, and
// Columns.Values in exactly that order. A reader needs Columns and Scan; a
// writer needs Columns, ID, Version, and Bind.
type ReadModelMapping[T any] struct {
	ID      func(T) uuid.UUID
	Version func(T) int64
	Columns ColumnMapping
	Scan    func(RowScanner) (T, error)
	Bind    func(T) ([]any, error)
}

type mappedTable struct {
	relation   string
	id         string
	version    string
	allColumns []string
	values     []string
}

func newMappedTable(tableName string, columns ColumnMapping) (mappedTable, error) {
	relation, err := quoteQualifiedTableName(tableName)
	if err != nil {
		return mappedTable{}, err
	}
	id, err := quoteReadPostgreSQLIdentifier(columns.ID)
	if err != nil {
		return mappedTable{}, fmt.Errorf("mapped ID column: %w", err)
	}
	version, err := quoteReadPostgreSQLIdentifier(columns.Version)
	if err != nil {
		return mappedTable{}, fmt.Errorf("mapped version column: %w", err)
	}

	rawColumns := make([]string, 0, 2+len(columns.Values))
	rawColumns = append(rawColumns, columns.ID, columns.Version)
	rawColumns = append(rawColumns, columns.Values...)
	quotedColumns := make([]string, len(rawColumns))
	seen := make(map[string]struct{}, len(rawColumns))
	for i, name := range rawColumns {
		if _, exists := seen[name]; exists {
			return mappedTable{}, fmt.Errorf("mapped column %q is duplicated", name)
		}
		seen[name] = struct{}{}
		quoted, err := quoteReadPostgreSQLIdentifier(name)
		if err != nil {
			return mappedTable{}, fmt.Errorf("mapped column %d: %w", i, err)
		}
		quotedColumns[i] = quoted
	}
	return mappedTable{
		relation:   relation,
		id:         id,
		version:    version,
		allColumns: quotedColumns,
		values:     quotedColumns[2:],
	}, nil
}

func (t mappedTable) selectColumns() string { return strings.Join(t.allColumns, ", ") }

// MappedReadRepository reads explicit EF-style/columnar tables. GetByIDAsync
// selects the highest Version for the ID; pages use ascending ID as their
// deterministic order. A unique ID is required by the paired mapped writer.
type MappedReadRepository[T any] struct {
	pool    *pgxpool.Pool
	mapping ReadModelMapping[T]
	table   mappedTable
	logger  *slog.Logger
}

// NewMappedReadRepository validates table/column identifiers and Scan before
// constructing a reader. The logger may be nil.
func NewMappedReadRepository[T any](pool *pgxpool.Pool, tableName string, mapping ReadModelMapping[T], logger *slog.Logger) (*MappedReadRepository[T], error) {
	table, err := newMappedTable(tableName, mapping.Columns)
	if err != nil {
		return nil, fmt.Errorf("new mapped read repository: %w", err)
	}
	if mapping.Scan == nil {
		return nil, fmt.Errorf("new mapped read repository: nil Scan callback")
	}
	return &MappedReadRepository[T]{pool: pool, mapping: mapping, table: table, logger: logger}, nil
}

// GetByIDAsync returns the latest version for id. A missing ID preserves
// pgx.ErrNoRows through error wrapping.
func (r *MappedReadRepository[T]) GetByIDAsync(ctx context.Context, id uuid.UUID) (T, error) {
	var zero T
	if r.pool == nil {
		return zero, fmt.Errorf("get mapped read model: nil PostgreSQL pool")
	}
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE %s = $1 ORDER BY %s DESC LIMIT 1`,
		r.table.selectColumns(), r.table.relation, r.table.id, r.table.version)
	model, err := r.mapping.Scan(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		return zero, fmt.Errorf("get mapped read model by id: %w", err)
	}
	return model, nil
}

// GetAllAsync returns a deterministic page ordered by ascending ID. Page and
// PageSize must both be at least one.
func (r *MappedReadRepository[T]) GetAllAsync(ctx context.Context, paging characteristics.Paging) ([]T, error) {
	limit, offset, err := validatePaging(paging)
	if err != nil {
		return nil, err
	}
	if r.pool == nil {
		return nil, fmt.Errorf("get all mapped read models: nil PostgreSQL pool")
	}
	query := fmt.Sprintf(`SELECT %s FROM %s ORDER BY %s ASC LIMIT $1 OFFSET $2`,
		r.table.selectColumns(), r.table.relation, r.table.id)
	rows, err := r.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get all mapped read models: %w", err)
	}
	defer rows.Close()

	var models []T
	for rows.Next() {
		model, err := r.mapping.Scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scan mapped read model: %w", err)
		}
		models = append(models, model)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mapped read models: %w", err)
	}
	return models, nil
}

// CountAsync counts all mapped rows.
func (r *MappedReadRepository[T]) CountAsync(ctx context.Context) (int64, error) {
	if r.pool == nil {
		return 0, fmt.Errorf("count mapped read models: nil PostgreSQL pool")
	}
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s`, r.table.relation)
	var count int64
	if err := r.pool.QueryRow(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("count mapped read models: %w", err)
	}
	return count, nil
}

// MappedReadModelStore performs versioned writes to an explicit columnar table.
type MappedReadModelStore[T any] struct {
	pool      *pgxpool.Pool
	mapping   ReadModelMapping[T]
	table     mappedTable
	upsertSQL string
	logger    *slog.Logger
}

// NewMappedReadModelStore validates identifiers and all write callbacks before
// constructing a store. The logger may be nil.
func NewMappedReadModelStore[T any](pool *pgxpool.Pool, tableName string, mapping ReadModelMapping[T], logger *slog.Logger) (*MappedReadModelStore[T], error) {
	table, err := newMappedTable(tableName, mapping.Columns)
	if err != nil {
		return nil, fmt.Errorf("new mapped read model store: %w", err)
	}
	if mapping.ID == nil {
		return nil, fmt.Errorf("new mapped read model store: nil ID callback")
	}
	if mapping.Version == nil {
		return nil, fmt.Errorf("new mapped read model store: nil Version callback")
	}
	if mapping.Bind == nil {
		return nil, fmt.Errorf("new mapped read model store: nil Bind callback")
	}

	columns := table.selectColumns()
	placeholders := make([]string, len(table.allColumns))
	for i := range placeholders {
		placeholders[i] = "$" + strconv.Itoa(i+1)
	}
	updates := make([]string, 0, 1+len(table.values))
	updates = append(updates, table.version+` = EXCLUDED.`+table.version)
	for _, column := range table.values {
		updates = append(updates, column+` = EXCLUDED.`+column)
	}
	upsertSQL := fmt.Sprintf(`INSERT INTO %s AS existing (%s) VALUES (%s)
		ON CONFLICT (%s) DO UPDATE SET %s
		WHERE existing.%s < EXCLUDED.%s`, table.relation, columns, strings.Join(placeholders, ", "),
		table.id, strings.Join(updates, ", "), table.version, table.version)
	return &MappedReadModelStore[T]{pool: pool, mapping: mapping, table: table, upsertSQL: upsertSQL, logger: logger}, nil
}

// UpsertAsync atomically inserts or updates in one SQL statement. Only an
// incoming Version strictly greater than the stored Version changes the row.
// Older and same-version payloads are successful no-ops (nil error); in
// particular, a different same-version payload never replaces the winner.
// The mapped table must have a unique constraint on Columns.ID.
func (s *MappedReadModelStore[T]) UpsertAsync(ctx context.Context, model T) error {
	id, version := s.mapping.ID(model), s.mapping.Version(model)
	values, err := s.mapping.Bind(model)
	if err != nil {
		return fmt.Errorf("bind mapped read model: %w", err)
	}
	if len(values) != len(s.table.values) {
		return fmt.Errorf("bind mapped read model: got %d values, want %d", len(values), len(s.table.values))
	}
	if s.pool == nil {
		return fmt.Errorf("upsert mapped read model: nil PostgreSQL pool")
	}
	args := make([]any, 0, 2+len(values))
	args = append(args, id, version)
	args = append(args, values...)
	if _, err := s.pool.Exec(ctx, s.upsertSQL, args...); err != nil {
		return fmt.Errorf("upsert mapped read model: %w", err)
	}
	if s.logger != nil {
		s.logger.Debug("upserted mapped read model", "id", id, "version", version)
	}
	return nil
}

// DeleteAsync is intentionally unsupported: no tombstone mapping exists here.
// It never physically deletes the row and never claims RS-010 protection.
func (s *MappedReadModelStore[T]) DeleteAsync(ctx context.Context, id uuid.UUID) error {
	return fmt.Errorf("%w: id=%s", ErrDeleteUnsupported, id)
}
