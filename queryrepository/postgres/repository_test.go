package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	seedworksrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
)

type contractDocument struct {
	ID uuid.UUID `json:"id"`
}

type contractMappedModel struct {
	ID      uuid.UUID
	Version int64
	Value   *string
	To      json.RawMessage
}

var (
	_ seedworksrepository.ReadRepository[contractDocument]    = (*ReadRepository[contractDocument])(nil)
	_ seedworksrepository.ReadModelStore[contractDocument]    = (*LegacyReadModelStore[contractDocument])(nil)
	_ seedworksrepository.ReadRepository[contractMappedModel] = (*MappedReadRepository[contractMappedModel])(nil)
	_ seedworksrepository.ReadModelStore[contractMappedModel] = (*MappedReadModelStore[contractMappedModel])(nil)
)

func TestQualifiedTableNamesAreValidatedAndQuoted(t *testing.T) {
	valid := map[string]string{
		"read_models":           `"read_models"`,
		"public.read_models":    `"public"."read_models"`,
		"ReadModel.MessageRows": `"ReadModel"."MessageRows"`,
	}
	for input, want := range valid {
		got, err := quoteQualifiedTableName(input)
		if err != nil || got != want {
			t.Errorf("quoteQualifiedTableName(%q) = %q, %v; want %q", input, got, err, want)
		}
	}

	invalid := []string{
		"",
		".read_models",
		"public.",
		"public.read_models.extra",
		" public.read_models",
		"public.read-models",
		"public.read_models; DROP SCHEMA public CASCADE; --",
		`public.read_models"; DROP SCHEMA public CASCADE; --`,
		"public.чтение",
		"public." + strings.Repeat("x", 64),
	}
	for _, input := range invalid {
		if got, err := quoteQualifiedTableName(input); err == nil {
			t.Errorf("quoteQualifiedTableName(%q) = %q, want an error", input, got)
		}
	}
}

func TestUnsafeTableNamesAreRejectedBeforeDatabaseAccess(t *testing.T) {
	const unsafe = `public.read_models"; DROP SCHEMA public CASCADE; --`
	ctx := context.Background()
	repo := NewReadRepository[contractDocument](nil, unsafe, nil)
	if _, err := repo.GetByIDAsync(ctx, uuid.New()); err == nil {
		t.Fatal("GetByIDAsync reached the database with an unsafe table name")
	}
	if _, err := repo.GetAllAsync(ctx, characteristics.NewPaging(1, 10)); err == nil {
		t.Fatal("GetAllAsync reached the database with an unsafe table name")
	}
	if _, err := repo.CountAsync(ctx); err == nil {
		t.Fatal("CountAsync reached the database with an unsafe table name")
	}

	store := NewReadModelStore(nil, unsafe, nil)
	if err := store.UpsertAsync(ctx, uuid.New(), contractDocument{}); err == nil {
		t.Fatal("legacy UpsertAsync reached the database with an unsafe table name")
	}
	if err := store.DeleteAsync(ctx, uuid.New()); err == nil {
		t.Fatal("legacy DeleteAsync reached the database with an unsafe table name")
	}
	if _, err := NewMappedReadRepository(nil, unsafe, validContractMapping(), nil); err == nil {
		t.Fatal("mapped repository accepted an unsafe table name")
	}
	if _, err := NewMappedReadModelStore(nil, unsafe, validContractMapping(), nil); err == nil {
		t.Fatal("mapped store accepted an unsafe table name")
	}
}

func TestReadRepositoryRejectsInvalidPagingBeforeDatabaseAccess(t *testing.T) {
	repo := NewReadRepository[contractDocument](nil, "public.read_models", nil)
	tests := []struct {
		name   string
		paging characteristics.Paging
	}{
		{name: "nil", paging: nil},
		{name: "zero page", paging: characteristics.NewPaging(0, 10)},
		{name: "negative page", paging: characteristics.NewPaging(-1, 10)},
		{name: "zero page size", paging: characteristics.NewPaging(1, 0)},
		{name: "negative page size", paging: characteristics.NewPaging(1, -10)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			models, err := repo.GetAllAsync(context.Background(), tc.paging)
			if !errors.Is(err, ErrInvalidPaging) {
				t.Fatalf("GetAllAsync error = %v, want ErrInvalidPaging", err)
			}
			if models != nil {
				t.Fatalf("models = %#v, want nil", models)
			}
		})
	}
}

type failingDocumentRows struct {
	value string
	next  bool
	err   error
}

func (r *failingDocumentRows) Next() bool {
	if !r.next {
		return false
	}
	r.next = false
	return true
}

func (r *failingDocumentRows) Scan(dest ...any) error {
	*(dest[0].(*[]byte)) = []byte(r.value)
	return nil
}

func (r *failingDocumentRows) Err() error { return r.err }

func TestDocumentRowsErrorIsReturned(t *testing.T) {
	iterationErr := errors.New("network failure while iterating")
	models, err := scanDocumentRows[contractDocument](&failingDocumentRows{
		value: `{"id":"00000000-0000-0000-0000-000000000001"}`,
		next:  true,
		err:   iterationErr,
	})
	if !errors.Is(err, iterationErr) {
		t.Fatalf("scanDocumentRows error = %v, want wrapped rows.Err", err)
	}
	if models != nil {
		t.Fatalf("models = %#v, want nil after rows.Err", models)
	}
}

func TestLegacyAdapterValidatesDependencies(t *testing.T) {
	ctx := context.Background()
	model := contractDocument{ID: uuid.New()}
	withoutExtractor := NewLegacyReadModelStore[contractDocument](NewReadModelStore(nil, "public.read_models", nil), nil)
	if err := withoutExtractor.UpsertAsync(ctx, model); err == nil {
		t.Fatal("legacy adapter accepted a nil ID extractor")
	}
	withoutStore := NewLegacyReadModelStore(nil, func(model contractDocument) uuid.UUID { return model.ID })
	if err := withoutStore.UpsertAsync(ctx, model); err == nil {
		t.Fatal("legacy adapter accepted a nil store")
	}
	if err := withoutStore.DeleteAsync(ctx, model.ID); err == nil {
		t.Fatal("legacy adapter delete accepted a nil store")
	}
}

func TestMappedMappingValidation(t *testing.T) {
	if _, err := NewMappedReadRepository[contractMappedModel](nil, "ReadModel.MessageRows", ReadModelMapping[contractMappedModel]{}, nil); err == nil {
		t.Fatal("mapped repository accepted an empty mapping")
	}
	if _, err := NewMappedReadModelStore[contractMappedModel](nil, "ReadModel.MessageRows", ReadModelMapping[contractMappedModel]{}, nil); err == nil {
		t.Fatal("mapped store accepted an empty mapping")
	}

	unsafeColumns := validContractMapping()
	unsafeColumns.Columns.Values = []string{`Value"; DROP TABLE "ReadModel"."MessageRows"; --`, "To"}
	if _, err := NewMappedReadModelStore(nil, "ReadModel.MessageRows", unsafeColumns, nil); err == nil {
		t.Fatal("mapped store accepted an unsafe value column")
	}

	duplicateColumns := validContractMapping()
	duplicateColumns.Columns.Values = []string{"Id", "To"}
	if _, err := NewMappedReadModelStore(nil, "ReadModel.MessageRows", duplicateColumns, nil); err == nil {
		t.Fatal("mapped store accepted duplicate ID/value columns")
	}
}

func TestMappedStoreValidatesBindArityBeforeDatabaseAccess(t *testing.T) {
	mapping := validContractMapping()
	mapping.Bind = func(contractMappedModel) ([]any, error) { return []any{nil}, nil }
	store, err := NewMappedReadModelStore(nil, "ReadModel.MessageRows", mapping, nil)
	if err != nil {
		t.Fatalf("NewMappedReadModelStore: %v", err)
	}
	if err := store.UpsertAsync(context.Background(), contractMappedModel{}); err == nil {
		t.Fatal("UpsertAsync accepted too few bound values")
	}
}

func TestMappedDeleteIsExplicitlyUnsupported(t *testing.T) {
	store, err := NewMappedReadModelStore(nil, "ReadModel.MessageRows", validContractMapping(), nil)
	if err != nil {
		t.Fatalf("NewMappedReadModelStore: %v", err)
	}
	err = store.DeleteAsync(context.Background(), uuid.New())
	if !errors.Is(err, ErrDeleteUnsupported) {
		t.Fatalf("DeleteAsync error = %v, want ErrDeleteUnsupported", err)
	}
}

func validContractMapping() ReadModelMapping[contractMappedModel] {
	return ReadModelMapping[contractMappedModel]{
		ID:      func(model contractMappedModel) uuid.UUID { return model.ID },
		Version: func(model contractMappedModel) int64 { return model.Version },
		Columns: ColumnMapping{ID: "Id", Version: "Version", Values: []string{"Value", "To"}},
		Scan: func(scanner RowScanner) (contractMappedModel, error) {
			var model contractMappedModel
			err := scanner.Scan(&model.ID, &model.Version, &model.Value, &model.To)
			return model, err
		},
		Bind: func(model contractMappedModel) ([]any, error) {
			return []any{model.Value, model.To}, nil
		},
	}
}
