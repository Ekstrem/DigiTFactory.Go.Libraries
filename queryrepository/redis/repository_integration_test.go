//go:build integration

package redis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const defaultIntegrationRedisAddress = "127.0.0.1:6379"

type integrationReadModel struct {
	ID      uuid.UUID `json:"id"`
	Version int64     `json:"version"`
	Text    string    `json:"text"`
}

func TestIntegrationVersionedRedisCRUDPagingAndModelScopedCount(t *testing.T) {
	client, keyPrefix := newIntegrationRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := DefaultOptions()
	opts.KeyPrefix = keyPrefix
	opts.ScanCount = 1 // exercise multiple real SCAN cursor iterations
	repo, err := NewVersionedReadRepository[integrationReadModel](client, opts, "Message", nil)
	if err != nil {
		t.Fatalf("NewVersionedReadRepository: %v", err)
	}
	store, err := NewVersionedReadModelStore(client, opts, "Message", integrationID, integrationVersion, nil)
	if err != nil {
		t.Fatalf("NewVersionedReadModelStore: %v", err)
	}
	models := []integrationReadModel{
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000003"), Version: 1, Text: "третий"},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Version: 1, Text: "Привет, мир 🌍"},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Version: 1, Text: "second"},
	}
	for _, model := range models {
		if err := store.UpsertAsync(ctx, model); err != nil {
			t.Fatalf("UpsertAsync(id=%s): %v", model.ID, err)
		}
	}
	got, err := repo.GetByIDAsync(ctx, models[1].ID)
	if err != nil {
		t.Fatalf("GetByIDAsync: %v", err)
	}
	if !reflect.DeepEqual(got, models[1]) {
		t.Fatalf("Unicode round trip\n got: %#v\nwant: %#v", got, models[1])
	}
	if _, err := repo.GetByIDAsync(ctx, uuid.New()); !errors.Is(err, goredis.Nil) {
		t.Fatalf("missing GetByIDAsync error = %v, want redis.Nil", err)
	}

	assertIntegrationPage(t, ctx, repo, 1, 2, []integrationReadModel{models[1], models[2]})
	assertIntegrationPage(t, ctx, repo, 2, 2, []integrationReadModel{models[0]})
	assertIntegrationPage(t, ctx, repo, 3, 2, []integrationReadModel{})
	if count, err := repo.CountAsync(ctx); err != nil || count != 3 {
		t.Fatalf("CountAsync = %d, %v; want 3", count, err)
	}

	otherRepo, err := NewVersionedReadRepository[integrationReadModel](client, opts, "Other", nil)
	if err != nil {
		t.Fatal(err)
	}
	otherStore, err := NewVersionedReadModelStore(client, opts, "Other", integrationID, integrationVersion, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		model := integrationReadModel{ID: uuid.New(), Version: 1, Text: fmt.Sprintf("other-%d", i)}
		if err := otherStore.UpsertAsync(ctx, model); err != nil {
			t.Fatalf("other UpsertAsync: %v", err)
		}
	}
	if count, err := repo.CountAsync(ctx); err != nil || count != 3 {
		t.Fatalf("Message CountAsync with Other keys = %d, %v; want 3", count, err)
	}
	if count, err := otherRepo.CountAsync(ctx); err != nil || count != 2 {
		t.Fatalf("Other CountAsync = %d, %v; want 2", count, err)
	}

	if err := store.DeleteAsync(ctx, models[0].ID); err != nil {
		t.Fatalf("DeleteAsync: %v", err)
	}
	if _, err := repo.GetByIDAsync(ctx, models[0].ID); !errors.Is(err, goredis.Nil) {
		t.Fatalf("deleted GetByIDAsync error = %v, want redis.Nil", err)
	}
	if count, err := repo.CountAsync(ctx); err != nil || count != 2 {
		t.Fatalf("CountAsync after delete = %d, %v; want 2", count, err)
	}
}

func TestIntegrationVersionedRedisTTLExpires(t *testing.T) {
	client, keyPrefix := newIntegrationRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	opts := DefaultOptions()
	opts.KeyPrefix = keyPrefix
	opts.TTL = 200 * time.Millisecond
	repo, err := NewVersionedReadRepository[integrationReadModel](client, opts, "Expiring", nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewVersionedReadModelStore(client, opts, "Expiring", integrationID, integrationVersion, nil)
	if err != nil {
		t.Fatal(err)
	}
	model := integrationReadModel{ID: uuid.New(), Version: 1, Text: "short lived"}
	if err := store.UpsertAsync(ctx, model); err != nil {
		t.Fatalf("UpsertAsync with TTL: %v", err)
	}
	key := modelKey(opts.KeyPrefix, "Expiring", model.ID)
	ttl, err := client.PTTL(ctx, key).Result()
	if err != nil {
		t.Fatalf("PTTL: %v", err)
	}
	if ttl <= 0 || ttl > opts.TTL {
		t.Fatalf("PTTL = %v, want (0, %v]", ttl, opts.TTL)
	}
	if got, err := repo.GetByIDAsync(ctx, model.ID); err != nil || !reflect.DeepEqual(got, model) {
		t.Fatalf("GetByIDAsync before expiration = %#v, %v", got, err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := repo.GetByIDAsync(ctx, model.ID)
		if errors.Is(err, goredis.Nil) {
			break
		}
		if err != nil {
			t.Fatalf("GetByIDAsync while awaiting expiration: %v", err)
		}
		if time.Now().After(deadline) {
			t.Fatal("key did not expire within 5 seconds")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestIntegrationVersionedRedisConcurrentWritesKeepHighestVersion(t *testing.T) {
	client, keyPrefix := newIntegrationRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	opts := DefaultOptions()
	opts.KeyPrefix = keyPrefix
	repo, err := NewVersionedReadRepository[integrationReadModel](client, opts, "Race", nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewVersionedReadModelStore(client, opts, "Race", integrationID, integrationVersion, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	if err := store.UpsertAsync(ctx, integrationReadModel{ID: id, Version: 0, Text: "initial"}); err != nil {
		t.Fatal(err)
	}

	const writers = 24
	start := make(chan struct{})
	errs := make(chan error, writers)
	var wg sync.WaitGroup
	for version := int64(1); version <= writers; version++ {
		version := version
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			model := integrationReadModel{ID: id, Version: version, Text: fmt.Sprintf("version-%d", version)}
			if err := store.UpsertAsync(ctx, model); err != nil {
				errs <- fmt.Errorf("version %d: %w", version, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		return
	}
	assertIntegrationWinner(t, ctx, repo, id, writers, fmt.Sprintf("version-%d", writers))

	// Both an old-after-new and a conflicting same-version payload are no-ops.
	for _, model := range []integrationReadModel{
		{ID: id, Version: writers - 1, Text: "late old payload"},
		{ID: id, Version: writers, Text: "same-version replacement"},
	} {
		if err := store.UpsertAsync(ctx, model); err != nil {
			t.Fatalf("stale/same-version UpsertAsync(%d): %v", model.Version, err)
		}
	}
	assertIntegrationWinner(t, ctx, repo, id, writers, fmt.Sprintf("version-%d", writers))
}

func newIntegrationRedis(t *testing.T) (*goredis.Client, string) {
	t.Helper()
	configured := strings.TrimSpace(os.Getenv("DTF_TEST_REDIS"))
	if configured == "" {
		t.Fatal("DTF_TEST_REDIS is required for integration tests; set a Redis address or redis:// URL (no skip in a required integration job)")
	}
	if configured == "1" || strings.EqualFold(configured, "true") {
		configured = defaultIntegrationRedisAddress
	}
	var (
		opts *goredis.Options
		err  error
	)
	if strings.Contains(configured, "://") {
		opts, err = goredis.ParseURL(configured)
		if err != nil {
			t.Fatalf("parse explicit DTF_TEST_REDIS: %v", err)
		}
	} else {
		opts = &goredis.Options{Addr: configured}
	}
	client := goredis.NewClient(opts)
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	})
	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		t.Fatalf("DTF_TEST_REDIS is explicitly configured but Redis is unavailable: %v", err)
	}

	// Never FLUSHDB: integration tests use and clean only their unique prefix.
	keyPrefix := "digitfactory:go-redis-integration:" + uuid.NewString() + ":"
	t.Cleanup(func() { cleanupIntegrationRedisPrefix(t, client, keyPrefix) })
	return client, keyPrefix
}

func cleanupIntegrationRedisPrefix(t *testing.T, client *goredis.Client, keyPrefix string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var cursor uint64
	for {
		keys, next, err := client.Scan(ctx, cursor, escapeRedisMatch(keyPrefix)+"*", 100).Result()
		if err != nil {
			t.Errorf("cleanup SCAN: %v", err)
			return
		}
		if len(keys) > 0 {
			if err := client.Del(ctx, keys...).Err(); err != nil {
				t.Errorf("cleanup DEL: %v", err)
				return
			}
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

func assertIntegrationPage(t *testing.T, ctx context.Context, repo *ReadRepository[integrationReadModel], page, size int, want []integrationReadModel) {
	t.Helper()
	got, err := repo.GetAllAsync(ctx, characteristics.NewPaging(page, size))
	if err != nil {
		t.Fatalf("GetAllAsync(page=%d,size=%d): %v", page, size, err)
	}
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetAllAsync(page=%d,size=%d)\n got: %#v\nwant: %#v", page, size, got, want)
	}
}

func assertIntegrationWinner(t *testing.T, ctx context.Context, repo *ReadRepository[integrationReadModel], id uuid.UUID, version int64, text string) {
	t.Helper()
	got, err := repo.GetByIDAsync(ctx, id)
	if err != nil {
		t.Fatalf("GetByIDAsync winner: %v", err)
	}
	if got.Version != version || got.Text != text {
		t.Fatalf("winner = %#v, want version=%d text=%q", got, version, text)
	}
}

func integrationID(model integrationReadModel) uuid.UUID { return model.ID }

func integrationVersion(model integrationReadModel) int64 { return model.Version }
