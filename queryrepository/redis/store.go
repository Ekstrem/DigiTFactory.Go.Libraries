package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	seedworksrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

// versionedUpsertScript compares fixed-width, sign-flipped hexadecimal versions
// lexicographically. This avoids Lua number rounding for int64 versions. A
// strictly newer version atomically replaces data/version and applies TTL;
// older and same-version writes return 0 without changing payload or TTL.
const versionedUpsertScript = `
local current = redis.call('HGET', KEYS[1], 'version')
if current then
  if string.len(current) ~= 16 or not string.match(current, '^[0-9a-f]+$') then
    return redis.error_reply('invalid stored read model version')
  end
  if current >= ARGV[1] then
    return 0
  end
end
redis.call('HSET', KEYS[1], 'version', ARGV[1], 'data', ARGV[2])
local ttl = tonumber(ARGV[3])
if ttl > 0 then
  redis.call('PEXPIRE', KEYS[1], ttl)
else
  redis.call('PERSIST', KEYS[1])
end
return 1
`

// ReadModelStore is the preserved legacy Redis document writer. It stores plain
// JSON strings at keyPrefix+id and is deliberately last-writer-wins.
type ReadModelStore struct {
	client    writeClient
	keyPrefix string
	logger    *slog.Logger
}

// NewReadModelStore создаёт Redis хранилище Read-моделей.
// Use VersionedReadModelStore when stale or same-version events must not win.
func NewReadModelStore(client *goredis.Client, keyPrefix string, logger *slog.Logger) *ReadModelStore {
	return newLegacyReadModelStore(asWriteClient(client), keyPrefix, logger)
}

func newLegacyReadModelStore(client writeClient, keyPrefix string, logger *slog.Logger) *ReadModelStore {
	return &ReadModelStore{client: client, keyPrefix: keyPrefix, logger: logger}
}

// UpsertAsync вставляет или обновляет Read-модель using legacy last-writer-wins
// semantics. It provides no version guard and no tombstone.
func (s *ReadModelStore) UpsertAsync(ctx context.Context, id uuid.UUID, model any) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("upsert legacy read model: %w", err)
	}
	if s == nil || s.client == nil {
		return fmt.Errorf("upsert legacy read model: nil Redis client")
	}
	data, err := json.Marshal(model)
	if err != nil {
		return fmt.Errorf("marshal read model: %w", err)
	}
	key := s.keyPrefix + id.String()
	if err := s.client.Set(ctx, key, data, 0).Err(); err != nil {
		return fmt.Errorf("redis SET legacy read model %q: %w", key, err)
	}
	if s.logger != nil {
		s.logger.Debug("upserted legacy read model in redis", "key", key)
	}
	return nil
}

// DeleteAsync physically deletes a legacy value. It is not a tombstone: a late
// replay can recreate the key, so this method does not claim RS-010 protection.
func (s *ReadModelStore) DeleteAsync(ctx context.Context, id uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delete legacy read model: %w", err)
	}
	if s == nil || s.client == nil {
		return fmt.Errorf("delete legacy read model: nil Redis client")
	}
	key := s.keyPrefix + id.String()
	if err := s.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("redis DEL legacy read model %q: %w", key, err)
	}
	if s.logger != nil {
		s.logger.Debug("physically deleted legacy read model from redis", "key", key)
	}
	return nil
}

// LegacyReadModelStore adapts the preserved id/data store to
// seedworks/repository.ReadModelStore[T]. It remains unversioned and
// last-writer-wins; DeleteAsync is physical and does not claim RS-010.
type LegacyReadModelStore[T any] struct {
	store *ReadModelStore
	getID func(T) uuid.UUID
}

var _ seedworksrepository.ReadModelStore[any] = (*LegacyReadModelStore[any])(nil)

// NewLegacyReadModelStore creates a typed adapter around the legacy store.
func NewLegacyReadModelStore[T any](store *ReadModelStore, getID func(T) uuid.UUID) *LegacyReadModelStore[T] {
	return &LegacyReadModelStore[T]{store: store, getID: getID}
}

// UpsertAsync extracts the ID and delegates to the unversioned legacy writer.
func (s *LegacyReadModelStore[T]) UpsertAsync(ctx context.Context, model T) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("upsert legacy read model: nil document store")
	}
	if s.getID == nil {
		return fmt.Errorf("upsert legacy read model: nil ID extractor")
	}
	return s.store.UpsertAsync(ctx, s.getID(model), model)
}

// DeleteAsync delegates the legacy physical delete; it does not write a
// tombstone and therefore provides no stale-replay/RS-010 guarantee.
func (s *LegacyReadModelStore[T]) DeleteAsync(ctx context.Context, id uuid.UUID) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("delete legacy read model: nil document store")
	}
	return s.store.DeleteAsync(ctx, id)
}

// VersionedReadModelStore stores raw model JSON in a Redis hash together with a
// version. One Lua EVAL performs compare-and-write atomically on the model key.
type VersionedReadModelStore[T any] struct {
	client     writeClient
	keyPrefix  string
	modelType  string
	ttl        time.Duration
	getID      func(T) uuid.UUID
	getVersion func(T) int64
	logger     *slog.Logger
}

var _ seedworksrepository.ReadModelStore[any] = (*VersionedReadModelStore[any])(nil)

// NewVersionedReadModelStore creates a model-scoped atomic writer. Keys are
// exactly {keyPrefix}{modelType}:{id}. The ID and Version callbacks are required.
func NewVersionedReadModelStore[T any](
	client *goredis.Client,
	opts Options,
	modelType string,
	getID func(T) uuid.UUID,
	getVersion func(T) int64,
	logger *slog.Logger,
) (*VersionedReadModelStore[T], error) {
	return newVersionedReadModelStore(asWriteClient(client), opts, modelType, getID, getVersion, logger)
}

func newVersionedReadModelStore[T any](
	client writeClient,
	opts Options,
	modelType string,
	getID func(T) uuid.UUID,
	getVersion func(T) int64,
	logger *slog.Logger,
) (*VersionedReadModelStore[T], error) {
	if modelType == "" {
		return nil, fmt.Errorf("new versioned Redis read model store: model type is empty")
	}
	if opts.TTL < 0 {
		return nil, fmt.Errorf("new versioned Redis read model store: TTL %s is negative", opts.TTL)
	}
	if getID == nil {
		return nil, fmt.Errorf("new versioned Redis read model store: nil ID extractor")
	}
	if getVersion == nil {
		return nil, fmt.Errorf("new versioned Redis read model store: nil version extractor")
	}
	return &VersionedReadModelStore[T]{
		client:     client,
		keyPrefix:  opts.KeyPrefix,
		modelType:  modelType,
		ttl:        opts.TTL,
		getID:      getID,
		getVersion: getVersion,
		logger:     logger,
	}, nil
}

// UpsertAsync atomically inserts or updates a model. Only a strictly greater
// version changes the hash. Older and same-version payloads are successful
// no-ops (nil error), so neither can replace the established winner.
func (s *VersionedReadModelStore[T]) UpsertAsync(ctx context.Context, model T) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("upsert versioned read model: %w", err)
	}
	if s == nil || s.client == nil {
		return fmt.Errorf("upsert versioned read model: nil Redis client")
	}
	id, version := s.getID(model), s.getVersion(model)
	data, err := json.Marshal(model)
	if err != nil {
		return fmt.Errorf("marshal versioned read model: %w", err)
	}
	key := modelKey(s.keyPrefix, s.modelType, id)
	result, err := s.client.Eval(
		ctx,
		versionedUpsertScript,
		[]string{key},
		encodeVersion(version),
		string(data),
		ttlMilliseconds(s.ttl),
	).Int64()
	if err != nil {
		return fmt.Errorf("redis EVAL versioned read model %q: %w", key, err)
	}
	if result != 0 && result != 1 {
		return fmt.Errorf("redis EVAL versioned read model %q: unexpected result %d", key, result)
	}
	if s.logger != nil {
		s.logger.Debug("evaluated versioned read model upsert", "key", key, "version", version, "applied", result == 1)
	}
	return nil
}

// DeleteAsync physically deletes both data and version. There is no tombstone:
// any later replay, including an older version, can recreate the key. Therefore
// this store does not claim RS-010 stale-replay protection after deletion.
func (s *VersionedReadModelStore[T]) DeleteAsync(ctx context.Context, id uuid.UUID) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delete versioned read model: %w", err)
	}
	if s == nil || s.client == nil {
		return fmt.Errorf("delete versioned read model: nil Redis client")
	}
	key := modelKey(s.keyPrefix, s.modelType, id)
	if err := s.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("redis DEL versioned read model %q: %w", key, err)
	}
	if s.logger != nil {
		s.logger.Debug("physically deleted versioned read model from redis; no tombstone retained", "key", key)
	}
	return nil
}

// encodeVersion maps signed int64 order to fixed-width hexadecimal string order
// by flipping the sign bit. Lua can consequently compare versions exactly.
func encodeVersion(version int64) string {
	return fmt.Sprintf("%016x", uint64(version)^(uint64(1)<<63))
}

func ttlMilliseconds(ttl time.Duration) int64 {
	milliseconds := ttl.Milliseconds()
	if ttl > 0 && milliseconds == 0 {
		return 1
	}
	return milliseconds
}
