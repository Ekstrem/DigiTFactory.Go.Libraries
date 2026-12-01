package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReadModelStore — PostgreSQL реализация хранилища Read-моделей.
type ReadModelStore struct {
	pool      *pgxpool.Pool
	tableName string
	logger    *slog.Logger
}

// NewReadModelStore создаёт PostgreSQL хранилище Read-моделей.
func NewReadModelStore(pool *pgxpool.Pool, tableName string, logger *slog.Logger) *ReadModelStore {
	return &ReadModelStore{pool: pool, tableName: tableName, logger: logger}
}

// UpsertAsync вставляет или обновляет Read-модель.
// Этот документный режим не версионируется: последний записавший побеждает.
func (s *ReadModelStore) UpsertAsync(ctx context.Context, id uuid.UUID, model any) error {
	table, err := quoteQualifiedTableName(s.tableName)
	if err != nil {
		return fmt.Errorf("upsert read model: %w", err)
	}
	data, err := json.Marshal(model)
	if err != nil {
		return fmt.Errorf("marshal read model: %w", err)
	}
	if s.pool == nil {
		return fmt.Errorf("upsert read model: nil PostgreSQL pool")
	}

	query := fmt.Sprintf(`INSERT INTO %s ("id", "data", "updated_at")
		VALUES ($1, $2::jsonb, NOW())
		ON CONFLICT ("id") DO UPDATE SET "data" = EXCLUDED."data", "updated_at" = NOW()`, table)

	if _, err := s.pool.Exec(ctx, query, id, string(data)); err != nil {
		return fmt.Errorf("upsert read model: %w", err)
	}
	if s.logger != nil {
		s.logger.Debug("upserted read model", "table", s.tableName, "id", id)
	}
	return nil
}

// DeleteAsync удаляет Read-модель по идентификатору.
// Физическое удаление не является tombstone и не обещает защиту RS-010.
func (s *ReadModelStore) DeleteAsync(ctx context.Context, id uuid.UUID) error {
	table, err := quoteQualifiedTableName(s.tableName)
	if err != nil {
		return fmt.Errorf("delete read model: %w", err)
	}
	if s.pool == nil {
		return fmt.Errorf("delete read model: nil PostgreSQL pool")
	}
	query := fmt.Sprintf(`DELETE FROM %s WHERE "id" = $1`, table)
	if _, err := s.pool.Exec(ctx, query, id); err != nil {
		return fmt.Errorf("delete read model: %w", err)
	}
	if s.logger != nil {
		s.logger.Debug("deleted read model", "table", s.tableName, "id", id)
	}
	return nil
}
