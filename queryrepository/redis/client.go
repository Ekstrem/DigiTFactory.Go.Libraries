package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// These deliberately small interfaces keep command behavior testable without a
// server or an additional mocking dependency. *redis.Client implements both.
type readClient interface {
	Get(ctx context.Context, key string) *goredis.StringCmd
	HGet(ctx context.Context, key, field string) *goredis.StringCmd
	Scan(ctx context.Context, cursor uint64, match string, count int64) *goredis.ScanCmd
}

type writeClient interface {
	Set(ctx context.Context, key string, value any, expiration time.Duration) *goredis.StatusCmd
	Del(ctx context.Context, keys ...string) *goredis.IntCmd
	Eval(ctx context.Context, script string, keys []string, args ...any) *goredis.Cmd
}

var (
	_ readClient  = (*goredis.Client)(nil)
	_ writeClient = (*goredis.Client)(nil)
)

func asReadClient(client *goredis.Client) readClient {
	if client == nil {
		return nil
	}
	return client
}

func asWriteClient(client *goredis.Client) writeClient {
	if client == nil {
		return nil
	}
	return client
}
