package scylla

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

// ReadModelStore is a typed ScyllaDB/Cassandra store implementing
// seedworks/repository.ReadModelStore[T].
//
// Stores created by NewReadModelStore are deliberately unversioned: writes are
// last-writer-wins and DeleteAsync is a physical delete, not a tombstone. A late
// replay can therefore recreate an older document. Use
// NewVersionedReadModelStore for LWT-protected writes; its DeleteAsync is
// explicitly unsupported because the shared interface has no tombstone version.
type ReadModelStore[T any] struct {
	core       *storeCore
	getID      func(T) uuid.UUID
	getVersion func(T) int64
	versioned  bool
}

// NewReadModelStore creates an unversioned typed store. getID extracts the
// persistent UUID from the model. The old id+model, no-context API is available
// through NewLegacyReadModelStore.
func NewReadModelStore[T any](session *gocql.Session, opts Options, modelType string, getID func(T) uuid.UUID, logger *slog.Logger) *ReadModelStore[T] {
	return newReadModelStore(wrapSession(session), opts, modelType, getID, logger)
}

func newReadModelStore[T any](session cqlSession, opts Options, modelType string, getID func(T) uuid.UUID, logger *slog.Logger) *ReadModelStore[T] {
	return &ReadModelStore[T]{
		core:  &storeCore{session: session, opts: opts, modelType: modelType, logger: logger},
		getID: getID,
	}
}

// NewVersionedReadModelStore creates a store whose writes use Cassandra/Scylla
// lightweight transactions. A new row is inserted with IF NOT EXISTS; an
// existing row is changed with IF version < ?. Equal/older versions return
// ErrVersionConflict and cannot overwrite a newer document. Every writer of a
// row must use versioned mode: unversioned writes intentionally clear version.
// A pre-existing unversioned row (version NULL) cannot be adopted and conflicts.
func NewVersionedReadModelStore[T any](session *gocql.Session, opts Options, modelType string, getID func(T) uuid.UUID, getVersion func(T) int64, logger *slog.Logger) *ReadModelStore[T] {
	return newVersionedReadModelStore(wrapSession(session), opts, modelType, getID, getVersion, logger)
}

func newVersionedReadModelStore[T any](session cqlSession, opts Options, modelType string, getID func(T) uuid.UUID, getVersion func(T) int64, logger *slog.Logger) *ReadModelStore[T] {
	store := newReadModelStore(session, opts, modelType, getID, logger)
	store.getVersion = getVersion
	store.versioned = true
	return store
}

// UpsertAsync inserts or updates a model. In versioned mode both conditional
// statements are atomic at the single-row key; no read-then-write race is used.
func (s *ReadModelStore[T]) UpsertAsync(ctx context.Context, model T) error {
	if err := checkContext(ctx); err != nil {
		return fmt.Errorf("scylla upsert: %w", err)
	}
	if s == nil || s.core == nil {
		return fmt.Errorf("scylla upsert: %w: nil store", ErrInvalidOptions)
	}
	opts, table, err := s.core.configuration()
	if err != nil {
		return fmt.Errorf("scylla upsert: %w", err)
	}
	if s.getID == nil {
		return fmt.Errorf("scylla upsert: %w: nil ID extractor", ErrInvalidOptions)
	}
	if s.versioned && s.getVersion == nil {
		return fmt.Errorf("scylla upsert: %w: nil version extractor", ErrInvalidOptions)
	}
	id := s.getID(model)
	data, err := json.Marshal(model)
	if err != nil {
		return fmt.Errorf("marshal read model: %w", err)
	}
	if s.versioned {
		err = s.core.upsertVersioned(ctx, table, opts.SerialConsistency, id, s.getVersion(model), string(data))
	} else {
		err = s.core.upsertUnversioned(ctx, table, id, string(data))
	}
	if err != nil {
		return err
	}
	if s.core.logger != nil {
		s.core.logger.Debug("upserted read model in scylla", "id", id, "modelType", s.core.modelType, "versioned", s.versioned)
	}
	return nil
}

// DeleteAsync physically deletes only (model_type, id) in unversioned mode. It
// cannot remove another model type sharing the UUID. Versioned mode returns
// ErrDeleteUnsupported and performs no write because no safe tombstone version
// is available through this method.
func (s *ReadModelStore[T]) DeleteAsync(ctx context.Context, id uuid.UUID) error {
	if err := checkContext(ctx); err != nil {
		return fmt.Errorf("scylla delete: %w", err)
	}
	if s == nil || s.core == nil {
		return fmt.Errorf("scylla delete: %w: nil store", ErrInvalidOptions)
	}
	if s.versioned {
		return fmt.Errorf("scylla delete: %w", ErrDeleteUnsupported)
	}
	_, table, err := s.core.configuration()
	if err != nil {
		return fmt.Errorf("scylla delete: %w", err)
	}
	if err := s.core.delete(ctx, table, id); err != nil {
		return err
	}
	if s.core.logger != nil {
		s.core.logger.Debug("deleted read model from scylla", "id", id, "modelType", s.core.modelType)
	}
	return nil
}

type storeCore struct {
	session   cqlSession
	opts      Options
	modelType string
	logger    *slog.Logger
}

func (s *storeCore) configuration() (Options, string, error) {
	if s == nil || s.session == nil {
		return Options{}, "", fmt.Errorf("%w: nil session", ErrInvalidOptions)
	}
	if s.modelType == "" {
		return Options{}, "", fmt.Errorf("%w: model type is empty", ErrInvalidOptions)
	}
	opts, err := normalizeOptions(s.opts)
	if err != nil {
		return Options{}, "", err
	}
	table, err := qualifiedTableName(opts)
	if err != nil {
		return Options{}, "", err
	}
	return opts, table, nil
}

func (s *storeCore) upsertUnversioned(ctx context.Context, table string, id uuid.UUID, data string) error {
	statement := fmt.Sprintf(`INSERT INTO %s (model_type, id, data, version, updated_at)
		VALUES (?, ?, ?, NULL, toTimestamp(now()))`, table)
	if err := s.session.Query(statement, s.modelType, cqlUUID(id), data).WithContext(ctx).Exec(); err != nil {
		return fmt.Errorf("scylla upsert: %w", err)
	}
	return nil
}

func (s *storeCore) upsertVersioned(ctx context.Context, table string, serial gocql.SerialConsistency, id uuid.UUID, version int64, data string) error {
	insert := fmt.Sprintf(`INSERT INTO %s (model_type, id, data, version, updated_at)
		VALUES (?, ?, ?, ?, toTimestamp(now())) IF NOT EXISTS`, table)
	applied, err := s.session.Query(insert, s.modelType, cqlUUID(id), data, version).
		WithContext(ctx).
		SerialConsistency(serial).
		MapScanCAS(make(map[string]any))
	if err != nil {
		return fmt.Errorf("scylla versioned insert: %w", err)
	}
	if applied {
		return nil
	}

	update := fmt.Sprintf(`UPDATE %s SET data = ?, version = ?, updated_at = toTimestamp(now())
		WHERE model_type = ? AND id = ? IF version < ?`, table)
	var currentVersion *int64
	applied, err = s.session.Query(update, data, version, s.modelType, cqlUUID(id), version).
		WithContext(ctx).
		SerialConsistency(serial).
		ScanCAS(&currentVersion)
	if err != nil {
		return fmt.Errorf("scylla versioned update: %w", err)
	}
	if !applied {
		var current any = "unknown"
		if currentVersion != nil {
			current = *currentVersion
		}
		return fmt.Errorf("%w: model type %q id %s supplied version %d current version %v", ErrVersionConflict, s.modelType, cqlUUID(id), version, current)
	}
	return nil
}

func (s *storeCore) delete(ctx context.Context, table string, id uuid.UUID) error {
	statement := fmt.Sprintf(`DELETE FROM %s WHERE model_type = ? AND id = ?`, table)
	if err := s.session.Query(statement, s.modelType, cqlUUID(id)).WithContext(ctx).Exec(); err != nil {
		return fmt.Errorf("scylla delete: %w", err)
	}
	return nil
}
