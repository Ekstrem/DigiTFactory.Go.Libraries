package redis

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	seedworksrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

// ReadRepository — Redis реализация репозитория чтения Read-моделей.
//
// The legacy constructor reads plain JSON string values at keyPrefix+id.
// NewVersionedReadRepository reads the versioned hash representation at the
// model-scoped {keyPrefix}{modelType}:{id} key layout.
type ReadRepository[T any] struct {
	client    readClient
	keyPrefix string
	modelType string
	scanCount int64
	versioned bool
	logger    *slog.Logger
}

var _ seedworksrepository.ReadRepository[any] = (*ReadRepository[any])(nil)

// NewReadRepository создаёт Redis репозиторий чтения.
//
// This preserves the legacy keyPrefix+id layout and plain JSON string values.
// Use NewVersionedReadRepository with a VersionedReadModelStore for model-type
// isolation, deterministic model keys, and atomic versioned writes.
func NewReadRepository[T any](client *goredis.Client, keyPrefix string, logger *slog.Logger) *ReadRepository[T] {
	return newLegacyReadRepository[T](asReadClient(client), keyPrefix, logger)
}

func newLegacyReadRepository[T any](client readClient, keyPrefix string, logger *slog.Logger) *ReadRepository[T] {
	return &ReadRepository[T]{client: client, keyPrefix: keyPrefix, scanCount: defaultScanCount, logger: logger}
}

// NewVersionedReadRepository creates a reader for hashes written by
// VersionedReadModelStore. Keys are exactly {keyPrefix}{modelType}:{id}.
// Options.TTL is writer-only and is ignored by this constructor.
func NewVersionedReadRepository[T any](client *goredis.Client, opts Options, modelType string, logger *slog.Logger) (*ReadRepository[T], error) {
	return newVersionedReadRepository[T](asReadClient(client), opts, modelType, logger)
}

func newVersionedReadRepository[T any](client readClient, opts Options, modelType string, logger *slog.Logger) (*ReadRepository[T], error) {
	if modelType == "" {
		return nil, fmt.Errorf("new versioned Redis read repository: model type is empty")
	}
	if opts.ScanCount < 0 {
		return nil, fmt.Errorf("new versioned Redis read repository: SCAN count %d is negative", opts.ScanCount)
	}
	scanCount := opts.ScanCount
	if scanCount == 0 {
		scanCount = defaultScanCount
	}
	return &ReadRepository[T]{
		client:    client,
		keyPrefix: opts.KeyPrefix,
		modelType: modelType,
		scanCount: scanCount,
		versioned: true,
		logger:    logger,
	}, nil
}

// GetByIDAsync получает Read-модель по идентификатору.
// A missing key or hash data field returns an error matching redis.Nil through
// errors.Is. Empty and malformed JSON are reported separately.
func (r *ReadRepository[T]) GetByIDAsync(ctx context.Context, id uuid.UUID) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, fmt.Errorf("get read model: %w", err)
	}
	if r == nil || r.client == nil {
		return zero, fmt.Errorf("get read model: nil Redis client")
	}
	key := r.key(id)
	data, err := r.read(ctx, key)
	if err != nil {
		return zero, fmt.Errorf("get read model %q: %w", key, err)
	}
	return decodeReadModel[T](key, data)
}

// GetAllAsync returns a deterministic page ordered by the full model key, which
// is ascending canonical UUID order within one model type. It exhausts every
// SCAN cursor, deduplicates repeated keys, sorts them, and fetches only the
// selected page. Like Redis SCAN itself, it is not a snapshot under concurrent
// inserts/deletes; deterministic ordering applies to a stable keyspace.
func (r *ReadRepository[T]) GetAllAsync(ctx context.Context, paging characteristics.Paging) ([]T, error) {
	limit, offset, err := validatePaging(paging)
	if err != nil {
		return nil, err
	}
	keys, err := r.scanKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("get all read models: %w", err)
	}
	if offset >= int64(len(keys)) {
		return []T{}, nil
	}
	start := int(offset)
	end := len(keys)
	if limit < int64(end-start) {
		end = start + int(limit)
	}
	models := make([]T, 0, end-start)
	for _, key := range keys[start:end] {
		data, err := r.read(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("get read model %q in page: %w", key, err)
		}
		model, err := decodeReadModel[T](key, data)
		if err != nil {
			return nil, fmt.Errorf("get all read models: %w", err)
		}
		models = append(models, model)
	}
	return models, nil
}

// CountAsync exhausts all SCAN iterations and counts unique matching keys. It
// does not use KEYS, stop at the first cursor, or add duplicate SCAN results.
func (r *ReadRepository[T]) CountAsync(ctx context.Context) (int64, error) {
	keys, err := r.scanKeys(ctx)
	if err != nil {
		return 0, fmt.Errorf("count read models: %w", err)
	}
	return int64(len(keys)), nil
}

func (r *ReadRepository[T]) key(id uuid.UUID) string {
	if r.versioned {
		return modelKey(r.keyPrefix, r.modelType, id)
	}
	return r.keyPrefix + id.String()
}

func (r *ReadRepository[T]) pattern() string {
	if r.versioned {
		return modelScanPattern(r.keyPrefix, r.modelType)
	}
	return legacyScanPattern(r.keyPrefix)
}

func (r *ReadRepository[T]) read(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.versioned {
		return r.client.HGet(ctx, key, "data").Bytes()
	}
	return r.client.Get(ctx, key).Bytes()
}

func (r *ReadRepository[T]) scanKeys(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.client == nil {
		return nil, fmt.Errorf("nil Redis client")
	}
	unique := make(map[string]struct{})
	var cursor uint64
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		keys, nextCursor, err := r.client.Scan(ctx, cursor, r.pattern(), r.scanCount).Result()
		if err != nil {
			return nil, fmt.Errorf("redis SCAN at cursor %d: %w", cursor, err)
		}
		for _, key := range keys {
			unique[key] = struct{}{}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	keys := make([]string, 0, len(unique))
	for key := range unique {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys, nil
}

func decodeReadModel[T any](key string, data []byte) (T, error) {
	var model T
	if len(bytes.TrimSpace(data)) == 0 {
		return model, fmt.Errorf("decode read model %q: %w", key, ErrEmptyReadModel)
	}
	if err := json.Unmarshal(data, &model); err != nil {
		return model, fmt.Errorf("unmarshal read model %q: %w", key, err)
	}
	return model, nil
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
