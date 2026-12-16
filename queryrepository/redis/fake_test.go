package redis

import (
	"context"
	"errors"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type fakeScanPage struct {
	keys       []string
	nextCursor uint64
	err        error
}

type fakeEvalCall struct {
	script string
	keys   []string
	args   []any
}

type fakeSetCall struct {
	key        string
	value      string
	expiration time.Duration
}

// fakeRedisClient implements the small production interfaces without a Redis
// server. Eval deliberately models the Lua script's strict fixed-width version
// comparison so unit tests can exercise stale and same-version writes.
type fakeRedisClient struct {
	mu sync.Mutex

	strings     map[string]string
	hashes      map[string]map[string]string
	expirations map[string]time.Duration
	scanPages   map[uint64]fakeScanPage

	calls        int
	scanCursors  []uint64
	scanPatterns []string
	scanCounts   []int64
	evalCalls    []fakeEvalCall
	setCalls     []fakeSetCall
	delCalls     [][]string

	evalErr    error
	evalResult *int64
}

func newFakeRedisClient() *fakeRedisClient {
	return &fakeRedisClient{
		strings:     make(map[string]string),
		hashes:      make(map[string]map[string]string),
		expirations: make(map[string]time.Duration),
		scanPages:   make(map[uint64]fakeScanPage),
	}
}

func (f *fakeRedisClient) beginCall() {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
}

func (f *fakeRedisClient) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeRedisClient) Get(ctx context.Context, key string) *goredis.StringCmd {
	f.beginCall()
	cmd := goredis.NewStringCmd(ctx)
	if err := ctx.Err(); err != nil {
		cmd.SetErr(err)
		return cmd
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.hashes[key]; exists {
		cmd.SetErr(errors.New("WRONGTYPE Operation against a key holding the wrong kind of value"))
		return cmd
	}
	value, exists := f.strings[key]
	if !exists {
		cmd.SetErr(goredis.Nil)
		return cmd
	}
	cmd.SetVal(value)
	return cmd
}

func (f *fakeRedisClient) HGet(ctx context.Context, key, field string) *goredis.StringCmd {
	f.beginCall()
	cmd := goredis.NewStringCmd(ctx)
	if err := ctx.Err(); err != nil {
		cmd.SetErr(err)
		return cmd
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.strings[key]; exists {
		cmd.SetErr(errors.New("WRONGTYPE Operation against a key holding the wrong kind of value"))
		return cmd
	}
	hash, exists := f.hashes[key]
	if !exists {
		cmd.SetErr(goredis.Nil)
		return cmd
	}
	value, exists := hash[field]
	if !exists {
		cmd.SetErr(goredis.Nil)
		return cmd
	}
	cmd.SetVal(value)
	return cmd
}

func (f *fakeRedisClient) Scan(ctx context.Context, cursor uint64, match string, count int64) *goredis.ScanCmd {
	f.beginCall()
	cmd := goredis.NewScanCmd(ctx, nil)
	f.mu.Lock()
	f.scanCursors = append(f.scanCursors, cursor)
	f.scanPatterns = append(f.scanPatterns, match)
	f.scanCounts = append(f.scanCounts, count)
	page, exists := f.scanPages[cursor]
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		cmd.SetErr(err)
		return cmd
	}
	if !exists {
		cmd.SetVal(nil, 0)
		return cmd
	}
	if page.err != nil {
		cmd.SetErr(page.err)
		return cmd
	}
	cmd.SetVal(append([]string(nil), page.keys...), page.nextCursor)
	return cmd
}

func (f *fakeRedisClient) Set(ctx context.Context, key string, value any, expiration time.Duration) *goredis.StatusCmd {
	f.beginCall()
	cmd := goredis.NewStatusCmd(ctx)
	if err := ctx.Err(); err != nil {
		cmd.SetErr(err)
		return cmd
	}
	text, ok := value.(string)
	if !ok {
		if bytes, bytesOK := value.([]byte); bytesOK {
			text = string(bytes)
			ok = true
		}
	}
	if !ok {
		cmd.SetErr(errors.New("fake SET value is not a string"))
		return cmd
	}
	f.mu.Lock()
	f.setCalls = append(f.setCalls, fakeSetCall{key: key, value: text, expiration: expiration})
	f.strings[key] = text
	delete(f.hashes, key)
	if expiration > 0 {
		f.expirations[key] = expiration
	} else {
		delete(f.expirations, key)
	}
	f.mu.Unlock()
	cmd.SetVal("OK")
	return cmd
}

func (f *fakeRedisClient) Del(ctx context.Context, keys ...string) *goredis.IntCmd {
	f.beginCall()
	cmd := goredis.NewIntCmd(ctx)
	if err := ctx.Err(); err != nil {
		cmd.SetErr(err)
		return cmd
	}
	f.mu.Lock()
	f.delCalls = append(f.delCalls, append([]string(nil), keys...))
	var deleted int64
	for _, key := range keys {
		_, stringExists := f.strings[key]
		_, hashExists := f.hashes[key]
		if stringExists || hashExists {
			deleted++
		}
		delete(f.strings, key)
		delete(f.hashes, key)
		delete(f.expirations, key)
	}
	f.mu.Unlock()
	cmd.SetVal(deleted)
	return cmd
}

func (f *fakeRedisClient) Eval(ctx context.Context, script string, keys []string, args ...any) *goredis.Cmd {
	f.beginCall()
	cmd := goredis.NewCmd(ctx)
	call := fakeEvalCall{script: script, keys: append([]string(nil), keys...), args: append([]any(nil), args...)}
	f.mu.Lock()
	f.evalCalls = append(f.evalCalls, call)
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		cmd.SetErr(err)
		return cmd
	}
	if f.evalErr != nil {
		cmd.SetErr(f.evalErr)
		return cmd
	}
	if script != versionedUpsertScript {
		cmd.SetErr(errors.New("fake received an unexpected Lua script"))
		return cmd
	}
	if len(keys) != 1 || len(args) != 3 {
		cmd.SetErr(errors.New("fake received invalid EVAL arity"))
		return cmd
	}
	incomingVersion, versionOK := args[0].(string)
	data, dataOK := args[1].(string)
	ttlMilliseconds, ttlOK := args[2].(int64)
	if !versionOK || !dataOK || !ttlOK {
		cmd.SetErr(errors.New("fake received invalid EVAL argument types"))
		return cmd
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	key := keys[0]
	if _, exists := f.strings[key]; exists {
		cmd.SetErr(errors.New("WRONGTYPE Operation against a key holding the wrong kind of value"))
		return cmd
	}
	currentVersion := ""
	if hash := f.hashes[key]; hash != nil {
		currentVersion = hash["version"]
	}
	if currentVersion != "" && currentVersion >= incomingVersion {
		cmd.SetVal(int64(0))
		return cmd
	}
	if f.hashes[key] == nil {
		f.hashes[key] = make(map[string]string)
	}
	f.hashes[key]["version"] = incomingVersion
	f.hashes[key]["data"] = data
	if ttlMilliseconds > 0 {
		f.expirations[key] = time.Duration(ttlMilliseconds) * time.Millisecond
	} else {
		delete(f.expirations, key)
	}
	if f.evalResult != nil {
		cmd.SetVal(*f.evalResult)
	} else {
		cmd.SetVal(int64(1))
	}
	return cmd
}

func (f *fakeRedisClient) putVersioned(key, data string, version int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hashes[key] = map[string]string{"version": encodeVersion(version), "data": data}
}

func (f *fakeRedisClient) data(key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if hash := f.hashes[key]; hash != nil {
		return hash["data"]
	}
	return f.strings[key]
}
