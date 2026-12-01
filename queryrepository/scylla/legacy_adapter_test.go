package scylla

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestLegacyReadRepositoryPreservesOldSignatures(t *testing.T) {
	id := uuid.New()
	value := `{"id":"` + id.String() + `"}`
	get := &fakeQuery{scan: func(dest ...any) error {
		*(dest[0].(**string)) = &value
		return nil
	}}
	count := &fakeQuery{scan: func(dest ...any) error {
		*(dest[0].(*int64)) = 1
		return nil
	}}
	session := newFakeSession(t, get, count)
	repo := newLegacyReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	if _, err := repo.GetByIDAsync(id); err != nil {
		t.Fatalf("legacy GetByIDAsync: %v", err)
	}
	if got, err := repo.CountAsync(); err != nil || got != 1 {
		t.Fatalf("legacy CountAsync = %d, %v", got, err)
	}
	if get.ctx == nil || count.ctx == nil {
		t.Error("legacy adapter did not supply background contexts")
	}
}

func TestLegacyGetAllReadsEveryDriverPageWithoutPartialSuccess(t *testing.T) {
	firstValue := `{"text":"first"}`
	secondValue := `{"text":"second"}`
	first := &fakeQuery{iter: &fakeIter{
		rows:      []func(...any) error{jsonRow(&firstValue)},
		pageState: []byte("page two"),
	}}
	second := &fakeQuery{iter: &fakeIter{rows: []func(...any) error{jsonRow(&secondValue)}}}
	session := newFakeSession(t, first, second)
	repo := newLegacyReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	items, err := repo.GetAllAsync(1)
	if err != nil || len(items) != 2 || items[0].Text != "first" || items[1].Text != "second" {
		t.Fatalf("legacy GetAllAsync = %#v, %v", items, err)
	}
	if first.pageSize != 1 || second.pageSize != 1 || string(second.pageState) != "page two" {
		t.Errorf("legacy driver paging not forwarded: first=%d second=%d state=%q", first.pageSize, second.pageSize, second.pageState)
	}

	iterationErr := errors.New("second page failed")
	failingFirst := &fakeQuery{iter: &fakeIter{rows: []func(...any) error{jsonRow(&firstValue)}, pageState: []byte("next")}}
	failingSecond := &fakeQuery{iter: &fakeIter{closeErr: iterationErr}}
	session = newFakeSession(t, failingFirst, failingSecond)
	repo = newLegacyReadRepository[contractModel](session, DefaultOptions(), "messages", nil)
	items, err = repo.GetAllAsync(10)
	if !errors.Is(err, iterationErr) || items != nil {
		t.Fatalf("legacy partial page result = %#v, %v; want nil and wrapped error", items, err)
	}
}

func TestLegacyStorePreservesOldSignaturesAndOffersContextVariants(t *testing.T) {
	id := uuid.New()
	upsert := &fakeQuery{}
	deleteQuery := &fakeQuery{}
	contextUpsert := &fakeQuery{}
	session := newFakeSession(t, upsert, deleteQuery, contextUpsert)
	store := newLegacyReadModelStore(session, DefaultOptions(), "messages", nil)
	if err := store.UpsertAsync(id, contractModel{ID: id}); err != nil {
		t.Fatalf("legacy UpsertAsync: %v", err)
	}
	if err := store.DeleteAsync(id); err != nil {
		t.Fatalf("legacy DeleteAsync: %v", err)
	}
	ctx := context.Background()
	if err := store.UpsertAsyncContext(ctx, id, contractModel{ID: id}); err != nil {
		t.Fatalf("legacy UpsertAsyncContext: %v", err)
	}
	if upsert.ctx == nil || deleteQuery.ctx == nil || contextUpsert.ctx != ctx {
		t.Error("legacy store context propagation is incorrect")
	}
}
