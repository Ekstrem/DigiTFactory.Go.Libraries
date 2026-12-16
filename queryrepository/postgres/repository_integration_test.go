//go:build integration

package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultReadIntegrationPostgresDSN = "postgres://postgres:postgres@127.0.0.1:5432/postgres?sslmode=disable"

type integrationDocument struct {
	ID       uuid.UUID `json:"id"`
	Text     string    `json:"text"`
	Number   int64     `json:"number"`
	Nullable *string   `json:"nullable"`
}

type integrationMappedModel struct {
	ID      uuid.UUID
	Version int64
	Value   *string
	To      json.RawMessage
}

func TestIntegrationLegacyDocumentRoundTripAndDeterministicPaging(t *testing.T) {
	pool := newReadIntegrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `CREATE SCHEMA "ReadSide"`); err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE "ReadSide"."Documents" (
		id uuid PRIMARY KEY,
		data jsonb NOT NULL,
		updated_at timestamptz NOT NULL DEFAULT NOW()
	)`); err != nil {
		t.Fatalf("create legacy document table: %v", err)
	}

	legacy := NewReadModelStore(pool, "ReadSide.Documents", nil)
	store := NewLegacyReadModelStore(legacy, func(model integrationDocument) uuid.UUID { return model.ID })
	repo := NewReadRepository[integrationDocument](pool, "ReadSide.Documents", nil)
	ids := integrationIDs()
	documents := []integrationDocument{
		{ID: ids[2], Text: "третий", Number: 3},
		{ID: ids[0], Text: "Привет, мир 🌍", Number: 9223372036854775807, Nullable: nil},
		{ID: ids[1], Text: "второй", Number: 2},
	}
	for _, document := range documents {
		if err := store.UpsertAsync(ctx, document); err != nil {
			t.Fatalf("legacy adapter UpsertAsync(%s): %v", document.ID, err)
		}
	}
	// Equal timestamps make ID, rather than insertion timing, the portable tie-breaker.
	if _, err := pool.Exec(ctx, `UPDATE "ReadSide"."Documents" SET updated_at = $1`, time.Unix(0, 0).UTC()); err != nil {
		t.Fatalf("create legacy paging tie: %v", err)
	}

	got, err := repo.GetByIDAsync(ctx, ids[0])
	if err != nil {
		t.Fatalf("legacy GetByIDAsync: %v", err)
	}
	if !reflect.DeepEqual(got, documents[1]) {
		t.Fatalf("legacy Unicode/int64/NULL round trip\n got: %#v\nwant: %#v", got, documents[1])
	}
	var number string
	var nullable *string
	if err := pool.QueryRow(ctx, `SELECT data->>'number', data->>'nullable' FROM "ReadSide"."Documents" WHERE id = $1`, ids[0]).Scan(&number, &nullable); err != nil {
		t.Fatalf("read raw legacy JSONB: %v", err)
	}
	if number != "9223372036854775807" || nullable != nil {
		t.Errorf("raw legacy JSONB number=%q nullable=%v, want exact int64 and JSON null", number, nullable)
	}

	assertLegacyPage(t, ctx, repo, 1, 2, ids[0], ids[1])
	assertLegacyPage(t, ctx, repo, 2, 2, ids[2])
	if count, err := repo.CountAsync(ctx); err != nil || count != 3 {
		t.Fatalf("legacy CountAsync = %d, %v; want 3", count, err)
	}
	if _, err := repo.GetByIDAsync(ctx, uuid.New()); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("legacy absent GetByIDAsync error = %v, want pgx.ErrNoRows", err)
	}

	if err := store.DeleteAsync(ctx, ids[2]); err != nil {
		t.Fatalf("legacy adapter DeleteAsync with nil logger: %v", err)
	}
	if count, err := repo.CountAsync(ctx); err != nil || count != 2 {
		t.Fatalf("legacy CountAsync after delete = %d, %v; want 2", count, err)
	}
	if _, err := repo.GetByIDAsync(ctx, ids[2]); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("legacy deleted GetByIDAsync error = %v, want pgx.ErrNoRows", err)
	}
}

func TestIntegrationMappedEFTableRoundTripPagingAndVersionGuard(t *testing.T) {
	pool := newReadIntegrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `CREATE SCHEMA "ReadModel"`); err != nil {
		t.Fatalf("create mapped schema: %v", err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE "ReadModel"."MessageRows" (
		"Id" uuid PRIMARY KEY,
		"Version" bigint NOT NULL,
		"Value" text NULL,
		"To" jsonb NULL
	)`); err != nil {
		t.Fatalf("create EF-like mapped table: %v", err)
	}

	mapping := integrationMapping()
	repo, err := NewMappedReadRepository(pool, "ReadModel.MessageRows", mapping, nil)
	if err != nil {
		t.Fatalf("NewMappedReadRepository: %v", err)
	}
	store, err := NewMappedReadModelStore(pool, "ReadModel.MessageRows", mapping, nil)
	if err != nil {
		t.Fatalf("NewMappedReadModelStore: %v", err)
	}

	ids := integrationIDs()
	unicodeValue := "Привет, мир 🌍"
	thirdValue := "third"
	initial := []integrationMappedModel{
		{ID: ids[2], Version: 1, Value: &thirdValue, To: json.RawMessage(`{"to":["третий"]}`)},
		{ID: ids[0], Version: 1, Value: nil, To: nil},
		{ID: ids[1], Version: 1, Value: &unicodeValue, To: json.RawMessage(`{"text":"Привет 🌍","number":9223372036854775807}`)},
	}
	for _, model := range initial {
		if err := store.UpsertAsync(ctx, model); err != nil {
			t.Fatalf("mapped UpsertAsync initial id=%s version=%d: %v", model.ID, model.Version, err)
		}
	}

	nullModel, err := repo.GetByIDAsync(ctx, ids[0])
	if err != nil {
		t.Fatalf("mapped NULL GetByIDAsync: %v", err)
	}
	if nullModel.Value != nil || nullModel.To != nil {
		t.Errorf("mapped SQL NULL round trip = value %v, To %v; want both nil", nullModel.Value, nullModel.To)
	}
	unicodeModel, err := repo.GetByIDAsync(ctx, ids[1])
	if err != nil {
		t.Fatalf("mapped Unicode GetByIDAsync: %v", err)
	}
	if unicodeModel.Value == nil || *unicodeModel.Value != unicodeValue {
		t.Errorf("mapped Unicode Value = %v, want %q", unicodeModel.Value, unicodeValue)
	}
	decoder := json.NewDecoder(bytes.NewReader(unicodeModel.To))
	decoder.UseNumber()
	var to map[string]any
	if err := decoder.Decode(&to); err != nil {
		t.Fatalf("decode mapped To JSONB: %v", err)
	}
	if to["text"] != "Привет 🌍" || to["number"].(json.Number).String() != "9223372036854775807" {
		t.Errorf("mapped To JSONB = %#v, want Unicode and exact int64", to)
	}

	assertMappedPage(t, ctx, repo, 1, 2, ids[0], ids[1])
	assertMappedPage(t, ctx, repo, 2, 2, ids[2])
	if count, err := repo.CountAsync(ctx); err != nil || count != 3 {
		t.Fatalf("mapped CountAsync = %d, %v; want 3", count, err)
	}
	if _, err := repo.GetByIDAsync(ctx, uuid.New()); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("mapped absent GetByIDAsync error = %v, want pgx.ErrNoRows", err)
	}

	v2Value := "version 2 must lose"
	v3Value := "version 3 must win"
	contenders := []integrationMappedModel{
		{ID: ids[1], Version: 2, Value: &v2Value, To: json.RawMessage(`{"version":2}`)},
		{ID: ids[1], Version: 3, Value: &v3Value, To: json.RawMessage(`{"version":3}`)},
	}
	start := make(chan struct{})
	results := make(chan error, len(contenders))
	for _, model := range contenders {
		go func() {
			<-start
			results <- store.UpsertAsync(ctx, model)
		}()
	}
	close(start)
	for range contenders {
		select {
		case err := <-results:
			if err != nil {
				t.Fatalf("concurrent mapped UpsertAsync: %v", err)
			}
		case <-ctx.Done():
			t.Fatalf("concurrent mapped upserts did not finish: %v", ctx.Err())
		}
	}
	assertMappedVersion(t, ctx, repo, contenders[1])

	staleValue := "stale must not mutate"
	stale := integrationMappedModel{ID: ids[1], Version: 2, Value: &staleValue, To: json.RawMessage(`{"version":-2}`)}
	if err := store.UpsertAsync(ctx, stale); err != nil {
		t.Fatalf("stale mapped UpsertAsync: %v", err)
	}
	assertMappedVersion(t, ctx, repo, contenders[1])

	sameVersionValue := "same version duplicate must not mutate"
	sameVersion := integrationMappedModel{ID: ids[1], Version: 3, Value: &sameVersionValue, To: json.RawMessage(`{"version":-3}`)}
	if err := store.UpsertAsync(ctx, sameVersion); err != nil {
		t.Fatalf("same-version mapped UpsertAsync: %v", err)
	}
	assertMappedVersion(t, ctx, repo, contenders[1])

	if err := store.DeleteAsync(ctx, ids[1]); !errors.Is(err, ErrDeleteUnsupported) {
		t.Fatalf("mapped DeleteAsync error = %v, want ErrDeleteUnsupported", err)
	}
	assertMappedVersion(t, ctx, repo, contenders[1])
}

func integrationMapping() ReadModelMapping[integrationMappedModel] {
	return ReadModelMapping[integrationMappedModel]{
		ID:      func(model integrationMappedModel) uuid.UUID { return model.ID },
		Version: func(model integrationMappedModel) int64 { return model.Version },
		Columns: ColumnMapping{ID: "Id", Version: "Version", Values: []string{"Value", "To"}},
		Scan: func(scanner RowScanner) (integrationMappedModel, error) {
			var model integrationMappedModel
			err := scanner.Scan(&model.ID, &model.Version, &model.Value, &model.To)
			return model, err
		},
		Bind: func(model integrationMappedModel) ([]any, error) {
			var value any
			if model.Value != nil {
				value = *model.Value
			}
			var to any
			if model.To != nil {
				to = model.To
			}
			return []any{value, to}, nil
		},
	}
}

func integrationIDs() []uuid.UUID {
	return []uuid.UUID{
		uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		uuid.MustParse("00000000-0000-0000-0000-000000000002"),
		uuid.MustParse("00000000-0000-0000-0000-000000000003"),
	}
}

func assertLegacyPage(t *testing.T, ctx context.Context, repo *ReadRepository[integrationDocument], page, size int, want ...uuid.UUID) {
	t.Helper()
	models, err := repo.GetAllAsync(ctx, characteristics.NewPaging(page, size))
	if err != nil {
		t.Fatalf("legacy GetAllAsync(page=%d,size=%d): %v", page, size, err)
	}
	assertModelIDs(t, models, want, func(model integrationDocument) uuid.UUID { return model.ID })
}

func assertMappedPage(t *testing.T, ctx context.Context, repo *MappedReadRepository[integrationMappedModel], page, size int, want ...uuid.UUID) {
	t.Helper()
	models, err := repo.GetAllAsync(ctx, characteristics.NewPaging(page, size))
	if err != nil {
		t.Fatalf("mapped GetAllAsync(page=%d,size=%d): %v", page, size, err)
	}
	assertModelIDs(t, models, want, func(model integrationMappedModel) uuid.UUID { return model.ID })
}

func assertModelIDs[T any](t *testing.T, models []T, want []uuid.UUID, id func(T) uuid.UUID) {
	t.Helper()
	if len(models) != len(want) {
		t.Fatalf("page length = %d, want %d; models=%#v", len(models), len(want), models)
	}
	for i := range want {
		if got := id(models[i]); got != want[i] {
			t.Errorf("page index %d ID = %s, want %s", i, got, want[i])
		}
	}
}

func assertMappedVersion(t *testing.T, ctx context.Context, repo *MappedReadRepository[integrationMappedModel], want integrationMappedModel) {
	t.Helper()
	got, err := repo.GetByIDAsync(ctx, want.ID)
	if err != nil {
		t.Fatalf("mapped GetByIDAsync(%s): %v", want.ID, err)
	}
	if got.Version != want.Version || got.Value == nil || want.Value == nil || *got.Value != *want.Value || !equalJSON(got.To, want.To) {
		t.Fatalf("mapped latest model\n got: %#v\nwant: %#v", got, want)
	}
}

func equalJSON(left, right json.RawMessage) bool {
	decode := func(data json.RawMessage) any {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		return value
	}
	leftValue, rightValue := decode(left), decode(right)
	if _, isError := leftValue.(error); isError {
		return false
	}
	if _, isError := rightValue.(error); isError {
		return false
	}
	return reflect.DeepEqual(leftValue, rightValue)
}

func newReadIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DTF_TEST_POSTGRES")
	if dsn == "" {
		dsn = defaultReadIntegrationPostgresDSN
	}
	adminConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse DTF_TEST_POSTGRES: %v", err)
	}
	if strings.EqualFold(adminConfig.Database, "Chat") {
		t.Fatal("refusing to use the existing Chat database as an integration admin connection")
	}

	connectCtx, connectCancel := context.WithTimeout(context.Background(), 15*time.Second)
	admin, err := pgx.ConnectConfig(connectCtx, adminConfig)
	connectCancel()
	if err != nil {
		t.Fatalf("real PostgreSQL is required for read integration tests (no skip): %v", err)
	}
	databaseName := "dtf_go_read_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	quotedDatabase := pgx.Identifier{databaseName}.Sanitize()
	createCtx, createCancel := context.WithTimeout(context.Background(), 20*time.Second)
	_, err = admin.Exec(createCtx, "CREATE DATABASE "+quotedDatabase)
	createCancel()
	if err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create disposable read database %s: %v", databaseName, err)
	}

	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP DATABASE "+quotedDatabase+" WITH (FORCE)"); err != nil {
			t.Errorf("drop disposable read database %s: %v", databaseName, err)
			_ = admin.Close(cleanupCtx)
			return
		}
		var exists bool
		if err := admin.QueryRow(cleanupCtx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", databaseName).Scan(&exists); err != nil {
			t.Errorf("verify disposable read database cleanup for %s: %v", databaseName, err)
		} else if exists {
			t.Errorf("disposable read database %s still exists after DROP DATABASE FORCE", databaseName)
		} else {
			t.Logf("dropped and verified disposable read database %s", databaseName)
		}
		if err := admin.Close(cleanupCtx); err != nil {
			t.Errorf("close read integration admin connection: %v", err)
		}
	})

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse read integration pool DSN: %v", err)
	}
	poolConfig.ConnConfig.Database = databaseName
	poolConfig.MaxConns = 8
	pool, err = pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		t.Fatalf("create read integration pool: %v", err)
	}
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = pool.Ping(pingCtx)
	pingCancel()
	if err != nil {
		t.Fatalf("ping disposable read database %s (no skip): %v", databaseName, err)
	}
	t.Logf("using disposable read database %s", databaseName)
	return pool
}
