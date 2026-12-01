package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// LegacyReadModelStore adapts the existing id/data/updated_at document store
// to seedworks/repository.ReadModelStore[T] without changing that store's API.
//
// This adapter is deliberately unversioned: UpsertAsync is last-writer-wins,
// so stale and same-version writes are not guarded. DeleteAsync is a physical
// delete, not a tombstone, and therefore does not establish RS-010 protection.
type LegacyReadModelStore[T any] struct {
	store *ReadModelStore
	getID func(T) uuid.UUID
}

// NewLegacyReadModelStore creates a typed adapter around the legacy document
// store. getID must return the model's persistent UUID.
func NewLegacyReadModelStore[T any](store *ReadModelStore, getID func(T) uuid.UUID) *LegacyReadModelStore[T] {
	return &LegacyReadModelStore[T]{store: store, getID: getID}
}

// UpsertAsync extracts the model ID and delegates to the unversioned legacy store.
func (s *LegacyReadModelStore[T]) UpsertAsync(ctx context.Context, model T) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("upsert legacy read model: nil document store")
	}
	if s.getID == nil {
		return fmt.Errorf("upsert legacy read model: nil ID extractor")
	}
	return s.store.UpsertAsync(ctx, s.getID(model), model)
}

// DeleteAsync delegates the legacy physical delete; it does not write a tombstone.
func (s *LegacyReadModelStore[T]) DeleteAsync(ctx context.Context, id uuid.UUID) error {
	if s == nil || s.store == nil {
		return fmt.Errorf("delete legacy read model: nil document store")
	}
	return s.store.DeleteAsync(ctx, id)
}
