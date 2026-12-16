package accepted

import "github.com/google/uuid"

type AnemicModel struct {
	id uuid.UUID
}

// NewDefaultAnemicModel mirrors the current Chat.Go factory signature.
func NewDefaultAnemicModel(id uuid.UUID) *AnemicModel {
	return &AnemicModel{id: id}
}
