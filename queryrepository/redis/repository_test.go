package redis

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	seedworksrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

type testReadModel struct {
	ID      uuid.UUID `json:"id"`
	Version int64     `json:"version"`
	Text    string    `json:"text"`
}

var (
	_ seedworksrepository.ReadRepository[testReadModel] = (*ReadRepository[testReadModel])(nil)
	_ seedworksrepository.ReadModelStore[testReadModel] = (*LegacyReadModelStore[testReadModel])(nil)
	_ seedworksrepository.ReadModelStore[testReadModel] = (*VersionedReadModelStore[testReadModel])(nil)
)

func TestModelKeyLayoutAndMatchEscaping(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	if got, want := modelKey("readmodel:", "Message", id), "readmodel:Message:"+id.String(); got != want {
		t.Fatalf("modelKey = %q, want %q", got, want)
	}
	if got, want := modelScanPattern("tenant:*\\", "Message[west]?"), `tenant:\*\\Message\[west\]\?:*`; got != want {
		t.Fatalf("modelScanPattern = %q, want %q", got, want)
	}
}

func TestVersionedRepositoryDeterministicPagingAcrossScanIterations(t *testing.T) {
	client := newFakeRedisClient()
	repo, err := newVersionedReadRepository[testReadModel](client, Options{KeyPrefix: "readmodel:", ScanCount: 2}, "Message", nil)
	if err != nil {
		t.Fatalf("newVersionedReadRepository: %v", err)
	}
	models := []testReadModel{
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000003"), Version: 3, Text: "third"},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Version: 1, Text: "first"},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Version: 2, Text: "second"},
	}
	for _, model := range models {
		data, marshalErr := json.Marshal(model)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		client.putVersioned(modelKey("readmodel:", "Message", model.ID), string(data), model.Version)
	}
	client.scanPages = map[uint64]fakeScanPage{
		0:  {keys: []string{modelKey("readmodel:", "Message", models[0].ID), modelKey("readmodel:", "Message", models[1].ID)}, nextCursor: 91},
		91: {keys: []string{modelKey("readmodel:", "Message", models[2].ID), modelKey("readmodel:", "Message", models[1].ID)}, nextCursor: 0},
	}

	assertModelPage(t, repo, 1, 2, []testReadModel{models[1], models[2]})
	assertModelPage(t, repo, 2, 2, []testReadModel{models[0]})
	assertModelPage(t, repo, 3, 2, []testReadModel{})

	client.mu.Lock()
	patterns := append([]string(nil), client.scanPatterns...)
	counts := append([]int64(nil), client.scanCounts...)
	client.mu.Unlock()
	if len(patterns) != 6 { // three pages, two SCAN iterations each
		t.Fatalf("SCAN pattern calls = %d, want 6", len(patterns))
	}
	for i := range patterns {
		if patterns[i] != "readmodel:Message:*" || counts[i] != 2 {
			t.Errorf("SCAN call %d = MATCH %q COUNT %d, want readmodel:Message:* and 2", i, patterns[i], counts[i])
		}
	}
}

func TestCountUsesEveryScanIterationAndDeduplicatesKeys(t *testing.T) {
	client := newFakeRedisClient()
	repo, err := newVersionedReadRepository[testReadModel](client, Options{KeyPrefix: "p:", ScanCount: 7}, "M", nil)
	if err != nil {
		t.Fatal(err)
	}
	client.scanPages = map[uint64]fakeScanPage{
		0:  {keys: []string{"p:M:3", "p:M:1"}, nextCursor: 12},
		12: {keys: []string{"p:M:2", "p:M:1"}, nextCursor: 99},
		99: {keys: []string{"p:M:4"}, nextCursor: 0},
	}
	count, err := repo.CountAsync(context.Background())
	if err != nil {
		t.Fatalf("CountAsync: %v", err)
	}
	if count != 4 {
		t.Fatalf("CountAsync = %d, want 4 unique keys", count)
	}
	client.mu.Lock()
	cursors := append([]uint64(nil), client.scanCursors...)
	client.mu.Unlock()
	if !reflect.DeepEqual(cursors, []uint64{0, 12, 99}) {
		t.Fatalf("SCAN cursors = %v, want [0 12 99]", cursors)
	}
}

func TestLegacyRepositoryRetainsPlainJSONKeys(t *testing.T) {
	client := newFakeRedisClient()
	repo := newLegacyReadRepository[testReadModel](client, "legacy:", nil)
	model := testReadModel{ID: uuid.New(), Text: "legacy"}
	data, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	client.strings["legacy:"+model.ID.String()] = string(data)
	got, err := repo.GetByIDAsync(context.Background(), model.ID)
	if err != nil {
		t.Fatalf("GetByIDAsync: %v", err)
	}
	if !reflect.DeepEqual(got, model) {
		t.Fatalf("GetByIDAsync = %#v, want %#v", got, model)
	}
}

func TestReadErrorsPreserveRedisNilAndRejectInvalidJSON(t *testing.T) {
	id := uuid.New()
	for _, versioned := range []bool{false, true} {
		t.Run("versioned="+strconv.FormatBool(versioned), func(t *testing.T) {
			client := newFakeRedisClient()
			var repo *ReadRepository[testReadModel]
			if versioned {
				var err error
				repo, err = newVersionedReadRepository[testReadModel](client, Options{KeyPrefix: "p:"}, "M", nil)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				repo = newLegacyReadRepository[testReadModel](client, "p:", nil)
			}
			key := "p:" + id.String()
			if versioned {
				key = modelKey("p:", "M", id)
			}
			if _, err := repo.GetByIDAsync(context.Background(), id); !errors.Is(err, goredis.Nil) {
				t.Fatalf("missing GetByIDAsync error = %v, want redis.Nil", err)
			}

			for _, tc := range []struct {
				name    string
				data    string
				wantErr error
			}{
				{name: "empty", data: "", wantErr: ErrEmptyReadModel},
				{name: "whitespace", data: " \n\t", wantErr: ErrEmptyReadModel},
				{name: "malformed", data: `{"id":`},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if versioned {
						client.putVersioned(key, tc.data, 1)
					} else {
						client.strings[key] = tc.data
					}
					_, err := repo.GetByIDAsync(context.Background(), id)
					if err == nil {
						t.Fatal("GetByIDAsync accepted invalid JSON")
					}
					if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
						t.Fatalf("error = %v, want %v", err, tc.wantErr)
					}
					if tc.name == "malformed" {
						var syntaxErr *json.SyntaxError
						if !errors.As(err, &syntaxErr) {
							t.Fatalf("malformed JSON error = %T %v, want wrapped *json.SyntaxError", err, err)
						}
					}
				})
			}
		})
	}
}

func TestGetAllReportsInvalidJSONAndScanErrors(t *testing.T) {
	client := newFakeRedisClient()
	repo, err := newVersionedReadRepository[testReadModel](client, Options{KeyPrefix: "p:"}, "M", nil)
	if err != nil {
		t.Fatal(err)
	}
	key := modelKey("p:", "M", uuid.New())
	client.putVersioned(key, "", 1)
	client.scanPages[0] = fakeScanPage{keys: []string{key}}
	if _, err := repo.GetAllAsync(context.Background(), characteristics.NewPaging(1, 1)); !errors.Is(err, ErrEmptyReadModel) {
		t.Fatalf("GetAllAsync empty JSON error = %v, want ErrEmptyReadModel", err)
	}

	scanErr := errors.New("SCAN failed")
	client.scanPages[0] = fakeScanPage{err: scanErr}
	if _, err := repo.GetAllAsync(context.Background(), characteristics.NewPaging(1, 1)); !errors.Is(err, scanErr) {
		t.Fatalf("GetAllAsync SCAN error = %v, want wrapped scan error", err)
	}
	if _, err := repo.CountAsync(context.Background()); !errors.Is(err, scanErr) {
		t.Fatalf("CountAsync SCAN error = %v, want wrapped scan error", err)
	}
}

func TestReadRepositoryRejectsInvalidPagingBeforeRedisAccess(t *testing.T) {
	client := newFakeRedisClient()
	repo, err := newVersionedReadRepository[testReadModel](client, Options{KeyPrefix: "p:"}, "M", nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		paging characteristics.Paging
	}{
		{name: "nil", paging: nil},
		{name: "zero page", paging: characteristics.NewPaging(0, 1)},
		{name: "negative page", paging: characteristics.NewPaging(-1, 1)},
		{name: "zero size", paging: characteristics.NewPaging(1, 0)},
		{name: "negative size", paging: characteristics.NewPaging(1, -1)},
	}
	if strconv.IntSize == 64 {
		tests = append(tests, struct {
			name   string
			paging characteristics.Paging
		}{name: "offset overflow", paging: characteristics.NewPaging(int(^uint(0)>>1), 2)})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if models, err := repo.GetAllAsync(context.Background(), tc.paging); !errors.Is(err, ErrInvalidPaging) || models != nil {
				t.Fatalf("GetAllAsync = %#v, %v; want nil, ErrInvalidPaging", models, err)
			}
		})
	}
	if client.callCount() != 0 {
		t.Fatalf("invalid paging made %d Redis calls, want 0", client.callCount())
	}
}

func TestReadOperationsHonorCancellationBeforeRedisAccess(t *testing.T) {
	client := newFakeRedisClient()
	repo, err := newVersionedReadRepository[testReadModel](client, Options{KeyPrefix: "p:"}, "M", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	operations := []struct {
		name string
		call func() error
	}{
		{name: "get", call: func() error { _, err := repo.GetByIDAsync(ctx, uuid.New()); return err }},
		{name: "get all", call: func() error { _, err := repo.GetAllAsync(ctx, characteristics.NewPaging(1, 1)); return err }},
		{name: "count", call: func() error { _, err := repo.CountAsync(ctx); return err }},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			if err := operation.call(); !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want context.Canceled", err)
			}
		})
	}
	if client.callCount() != 0 {
		t.Fatalf("canceled reads made %d Redis calls, want 0", client.callCount())
	}
}

func TestVersionEncodingOrdersAllInt64ValuesLexicographically(t *testing.T) {
	versions := []int64{-1 << 63, -1 << 62, -1, 0, 1, 1<<53 - 1, 1 << 53, 1<<63 - 2, 1<<63 - 1}
	for i, version := range versions {
		encoded := encodeVersion(version)
		if len(encoded) != 16 {
			t.Fatalf("encodeVersion(%d) = %q, want 16 characters", version, encoded)
		}
		if i > 0 && encodeVersion(versions[i-1]) >= encoded {
			t.Errorf("encoded versions are not strictly ordered at %d then %d", versions[i-1], version)
		}
	}
}

func TestVersionedConstructorValidation(t *testing.T) {
	client := newFakeRedisClient()
	if _, err := newVersionedReadRepository[testReadModel](client, Options{}, "", nil); err == nil {
		t.Fatal("repository accepted an empty model type")
	}
	if _, err := newVersionedReadRepository[testReadModel](client, Options{ScanCount: -1}, "M", nil); err == nil {
		t.Fatal("repository accepted a negative SCAN count")
	}
	if _, err := newVersionedReadModelStore(client, Options{TTL: -time.Second}, "M", func(testReadModel) uuid.UUID { return uuid.Nil }, func(testReadModel) int64 { return 0 }, nil); err == nil {
		t.Fatal("store accepted a negative TTL")
	}
	if _, err := newVersionedReadModelStore[testReadModel](client, Options{}, "M", nil, func(testReadModel) int64 { return 0 }, nil); err == nil {
		t.Fatal("store accepted a nil ID callback")
	}
	if _, err := newVersionedReadModelStore[testReadModel](client, Options{}, "M", func(testReadModel) uuid.UUID { return uuid.Nil }, nil, nil); err == nil {
		t.Fatal("store accepted a nil version callback")
	}
}

func assertModelPage(t *testing.T, repo *ReadRepository[testReadModel], page, size int, want []testReadModel) {
	t.Helper()
	got, err := repo.GetAllAsync(context.Background(), characteristics.NewPaging(page, size))
	if err != nil {
		t.Fatalf("GetAllAsync(page=%d,size=%d): %v", page, size, err)
	}
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GetAllAsync(page=%d,size=%d)\n got: %#v\nwant: %#v", page, size, got, want)
	}
	for _, model := range got {
		if strings.TrimSpace(model.Text) == "" {
			t.Errorf("page contains an empty model: %#v", model)
		}
	}
}
