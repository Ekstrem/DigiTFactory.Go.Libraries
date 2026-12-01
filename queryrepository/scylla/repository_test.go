package scylla

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	seedworksrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

type contractModel struct {
	ID       uuid.UUID `json:"id"`
	Version  int64     `json:"version"`
	Text     string    `json:"text"`
	Nullable *string   `json:"nullable"`
}

type queryContextKey struct{}

var (
	_ seedworksrepository.ReadRepository[contractModel] = (*ReadRepository[contractModel])(nil)
	_ seedworksrepository.ReadModelStore[contractModel] = (*ReadModelStore[contractModel])(nil)
)

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()
	if opts.PageSize != 100 {
		t.Errorf("PageSize = %d, want 100", opts.PageSize)
	}
	if opts.SerialConsistency != gocql.LocalSerial {
		t.Errorf("SerialConsistency = %v, want LOCAL_SERIAL", opts.SerialConsistency)
	}
	if opts.Keyspace != "read_models" || opts.TableName != "projections" || opts.Port != 9042 {
		t.Errorf("legacy defaults changed: %#v", opts)
	}
	if !opts.AutoCreateSchema || opts.ReplicationFactor != 1 || opts.ReplicationStrategy != "SimpleStrategy" {
		t.Errorf("schema defaults changed: %#v", opts)
	}
}

func TestReadRepositoryGetByIDUsesModelTypeAndID(t *testing.T) {
	id := uuid.New()
	want := contractModel{ID: id, Version: 9223372036854775807, Text: "Привет 🌍", Nullable: nil}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	query := &fakeQuery{scan: func(dest ...any) error {
		value := string(data)
		*(dest[0].(**string)) = &value
		return nil
	}}
	session := newFakeSession(t, query)
	ctx := context.WithValue(context.Background(), queryContextKey{}, "query context")
	repo := newReadRepository[contractModel](session, DefaultOptions(), "messages", nil)

	got, err := repo.GetByIDAsync(ctx, id)
	if err != nil {
		t.Fatalf("GetByIDAsync: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("model = %#v, want %#v", got, want)
	}
	session.assertDrained()
	assertCQL(t, query.statement, `SELECT data FROM "read_models"."projections" WHERE model_type = ? AND id = ?`)
	if !reflect.DeepEqual(query.values, []any{"messages", cqlUUID(id)}) {
		t.Errorf("bind values = %#v, want model type and id", query.values)
	}
	if query.ctx != ctx {
		t.Error("query did not receive the caller context")
	}
}

func TestReadRepositoryJSONAndScanErrors(t *testing.T) {
	id := uuid.New()
	tests := []struct {
		name    string
		query   *fakeQuery
		wantErr error
	}{
		{name: "not found", query: &fakeQuery{scanErr: gocql.ErrNotFound}, wantErr: gocql.ErrNotFound},
		{name: "CQL NULL", query: &fakeQuery{scan: func(dest ...any) error {
			*(dest[0].(**string)) = nil
			return nil
		}}, wantErr: ErrNullData},
		{name: "scan failure", query: &fakeQuery{scanErr: context.DeadlineExceeded}, wantErr: context.DeadlineExceeded},
		{name: "invalid JSON", query: &fakeQuery{scan: func(dest ...any) error {
			value := `{not-json`
			*(dest[0].(**string)) = &value
			return nil
		}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			session := newFakeSession(t, tc.query)
			repo := newReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
			got, err := repo.GetByIDAsync(context.Background(), id)
			if err == nil {
				t.Fatal("GetByIDAsync returned a nil error")
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("error = %v, want errors.Is(%v)", err, tc.wantErr)
			}
			if got != (contractModel{}) {
				t.Errorf("model = %#v, want zero value", got)
			}
		})
	}
}

func TestReadRepositoryJSONNullIsNotCQLNull(t *testing.T) {
	value := "null"
	query := &fakeQuery{scan: func(dest ...any) error {
		*(dest[0].(**string)) = &value
		return nil
	}}
	session := newFakeSession(t, query)
	repo := newReadRepository[*contractModel](session, DefaultOptions(), "messages", nil)
	got, err := repo.GetByIDAsync(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("GetByIDAsync JSON null: %v", err)
	}
	if got != nil {
		t.Fatalf("model = %#v, want nil for JSON null", got)
	}
}

func TestNumberedPagingIsExplicitlyUnsupported(t *testing.T) {
	session := newFakeSession(t)
	repo := newReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	for _, tc := range []struct {
		name    string
		paging  characteristics.Paging
		wantErr error
	}{
		{name: "nil", paging: nil, wantErr: ErrInvalidPaging},
		{name: "zero page", paging: characteristics.NewPaging(0, 10), wantErr: ErrInvalidPaging},
		{name: "zero size", paging: characteristics.NewPaging(1, 0), wantErr: ErrInvalidPaging},
		{name: "valid numbered page", paging: characteristics.NewPaging(1, 10), wantErr: ErrNumberedPagingUnsupported},
		{name: "later numbered page", paging: characteristics.NewPaging(2, 10), wantErr: ErrNumberedPagingUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items, err := repo.GetAllAsync(context.Background(), tc.paging)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want errors.Is(%v)", err, tc.wantErr)
			}
			if items != nil {
				t.Errorf("items = %#v, want nil", items)
			}
		})
	}
	if len(session.queries) != 0 {
		t.Fatal("numbered paging reached the database")
	}
}

func TestGetPageUsesDriverPagingStateAndReturnsOnlyCurrentPage(t *testing.T) {
	id1, id2 := uuid.New(), uuid.New()
	rows := []contractModel{{ID: id1, Text: "one"}, {ID: id2}}
	iter := &fakeIter{pageState: []byte("next opaque state")}
	for i := range rows {
		data, err := json.Marshal(rows[i])
		if err != nil {
			t.Fatal(err)
		}
		value := string(data)
		iter.rows = append(iter.rows, jsonRow(&value))
	}
	query := &fakeQuery{iter: iter}
	session := newFakeSession(t, query)
	opts := DefaultOptions()
	repo := newReadRepository[contractModel](session, opts, "messages", nil)
	initialState := []byte("opaque resume token")
	stateBefore := append([]byte(nil), initialState...)
	ctx := context.Background()

	page, err := repo.GetPageAsync(ctx, PageRequest{PageSize: 2, PageState: initialState})
	if err != nil {
		t.Fatalf("GetPageAsync: %v", err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != id1 || page.Items[1].ID != id2 {
		t.Errorf("page items = %#v", page.Items)
	}
	if string(page.NextPageState) != "next opaque state" {
		t.Errorf("next state = %q", page.NextPageState)
	}
	if query.pageSize != 2 || !query.pageStateSet || !reflect.DeepEqual(query.pageState, stateBefore) {
		t.Errorf("driver paging size=%d state=%q set=%v", query.pageSize, query.pageState, query.pageStateSet)
	}
	if query.ctx != ctx {
		t.Error("paging query did not receive context")
	}
	assertCQL(t, query.statement, `SELECT data FROM "read_models"."projections" WHERE model_type = ? ORDER BY id ASC`)
	if !reflect.DeepEqual(query.values, []any{"messages"}) {
		t.Errorf("bind values = %#v", query.values)
	}
}

func TestGetPageUsesConfiguredDefaultAndRejectsInvalidSize(t *testing.T) {
	opts := DefaultOptions()
	opts.PageSize = 7
	query := &fakeQuery{iter: &fakeIter{}}
	session := newFakeSession(t, query)
	repo := newReadRepository[contractModel](session, opts, "messages", nil)
	page, err := repo.GetPageAsync(context.Background(), PageRequest{})
	if err != nil || len(page.Items) != 0 || len(page.NextPageState) != 0 {
		t.Fatalf("empty page = %#v, %v", page, err)
	}
	if query.pageSize != 7 {
		t.Errorf("page size = %d, want configured default 7", query.pageSize)
	}
	if !query.pageStateSet {
		t.Error("first-page query did not explicitly set nil PageState to disable automatic fetching")
	}

	noQueries := newFakeSession(t)
	repo = newReadRepository[contractModel](noQueries, opts, "messages", nil)
	if _, err := repo.GetPageAsync(context.Background(), PageRequest{PageSize: -1}); !errors.Is(err, ErrInvalidPaging) {
		t.Fatalf("negative page size error = %v", err)
	}
}

func TestGetPageNeverReturnsPartialSuccess(t *testing.T) {
	iterationErr := errors.New("iteration failed")
	value := `{"id":"00000000-0000-0000-0000-000000000001"}`
	query := &fakeQuery{iter: &fakeIter{
		rows:      []func(...any) error{jsonRow(&value)},
		pageState: []byte("must not leak"),
		closeErr:  iterationErr,
	}}
	session := newFakeSession(t, query)
	repo := newReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	page, err := repo.GetPageAsync(context.Background(), PageRequest{})
	if !errors.Is(err, iterationErr) {
		t.Fatalf("error = %v, want iteration failure", err)
	}
	if page.Items != nil || page.NextPageState != nil {
		t.Errorf("partial page leaked: %#v", page)
	}
}

func TestCountIsScopedByModelTypeAndReturnsZeroOnError(t *testing.T) {
	query := &fakeQuery{scan: func(dest ...any) error {
		*(dest[0].(*int64)) = 42
		return nil
	}}
	session := newFakeSession(t, query)
	repo := newReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	count, err := repo.CountAsync(context.Background())
	if err != nil || count != 42 {
		t.Fatalf("CountAsync = %d, %v", count, err)
	}
	assertCQL(t, query.statement, `SELECT COUNT(*) FROM "read_models"."projections" WHERE model_type = ?`)
	if !reflect.DeepEqual(query.values, []any{"messages"}) {
		t.Errorf("count bind values = %#v", query.values)
	}

	failure := &fakeQuery{scanErr: context.DeadlineExceeded}
	session = newFakeSession(t, failure)
	repo = newReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	count, err = repo.CountAsync(context.Background())
	if count != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("failed CountAsync = %d, %v; want zero and wrapped cause", count, err)
	}
}

func TestReadOperationsHonorAlreadyCanceledContextBeforeDatabaseAccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session := newFakeSession(t)
	repo := newReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	if _, err := repo.GetByIDAsync(ctx, uuid.New()); !errors.Is(err, context.Canceled) {
		t.Errorf("GetByIDAsync error = %v", err)
	}
	if _, err := repo.GetPageAsync(ctx, PageRequest{}); !errors.Is(err, context.Canceled) {
		t.Errorf("GetPageAsync error = %v", err)
	}
	if _, err := repo.CountAsync(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("CountAsync error = %v", err)
	}
	if len(session.queries) != 0 {
		t.Fatal("canceled operations reached the database")
	}
}

func TestInvalidIdentifiersAndModelTypeFailBeforeDatabaseAccess(t *testing.T) {
	ctx := context.Background()
	for _, opts := range []Options{
		{Keyspace: `bad"; DROP KEYSPACE "x"; --`, TableName: "projections"},
		{Keyspace: "read_models", TableName: `bad"; DROP TABLE "x"; --`},
	} {
		repo := newReadRepository[contractModel](newFakeSession(t), opts, "messages", nil)
		if _, err := repo.GetByIDAsync(ctx, uuid.New()); !errors.Is(err, ErrInvalidOptions) {
			t.Errorf("GetByIDAsync unsafe options error = %v", err)
		}
	}
	repo := newReadRepository[contractModel](newFakeSession(t), DefaultOptions(), "", nil)
	if _, err := repo.CountAsync(ctx); !errors.Is(err, ErrInvalidOptions) {
		t.Errorf("empty model type error = %v", err)
	}
}

func assertCQL(t *testing.T, got, want string) {
	t.Helper()
	got = strings.Join(strings.Fields(got), " ")
	want = strings.Join(strings.Fields(want), " ")
	if got != want {
		t.Errorf("CQL\n got: %s\nwant: %s", got, want)
	}
}
